package directstream

import (
	"seanime/internal/api/anilist"
	"seanime/internal/database/db"
	"seanime/internal/database/db_bridge"
	"seanime/internal/events"
	"seanime/internal/library/anime"
	"seanime/internal/matroska"
	"seanime/internal/mkvparser"
	"seanime/internal/player"
	"seanime/internal/util"
	"seanime/internal/videocore"
	"testing"
	"time"

	"github.com/goccy/go-json"
	"github.com/stretchr/testify/require"
)

type captureTrackWSEventManager struct {
	*events.MockWSEventManager
	sent []capturedTrackEvent
}

type capturedTrackEvent struct {
	clientID string
	event    string
	payload  interface{}
}

func (c *captureTrackWSEventManager) SendEventTo(clientID string, t string, payload interface{}, noLog ...bool) {
	c.sent = append(c.sent, capturedTrackEvent{clientID: clientID, event: t, payload: payload})
}

func (c *captureTrackWSEventManager) SendEvent(t string, payload interface{}) {
	c.sent = append(c.sent, capturedTrackEvent{event: t, payload: payload})
}

func testDualAudioPlaybackInfo(id string, hls bool) *player.PlaybackInfo {
	format := ""
	if hls {
		format = "hls"
	}
	return &player.PlaybackInfo{
		ID:             id,
		DeliveryFormat: format,
		MkvMetadata: &mkvparser.Metadata{
			AudioTracks: []*mkvparser.TrackInfo{
				{Number: 2, Type: mkvparser.TrackTypeAudio, Language: "jpn", LanguageIETF: "ja", Name: "Japanese"},
				{Number: 3, Type: mkvparser.TrackTypeAudio, LanguageIETF: "en", Name: "English"},
			},
			SubtitleTracks: []*mkvparser.TrackInfo{
				{Number: 4, Type: mkvparser.TrackTypeSubtitle, LanguageIETF: "en", Name: "English"},
				{Number: 5, Type: mkvparser.TrackTypeSubtitle, LanguageIETF: "en", Name: "English [CC]"},
				{Number: 6, Type: mkvparser.TrackTypeSubtitle, LanguageIETF: "en", Name: "English [Signs]"},
			},
		},
	}
}

func TestDirectStream_ApplyAndRememberTrackPreferences(t *testing.T) {
	logger := util.NewLogger()
	database, err := db.NewDatabase(t.TempDir(), "directstream-tracks", logger)
	require.NoError(t, err)

	ws := &captureTrackWSEventManager{
		MockWSEventManager: events.NewMockWSEventManager(logger),
	}
	vc := videocore.New(videocore.NewVideoCoreOptions{
		WsEventManager: ws,
		Logger:         logger,
	})
	vc.Start()
	defer vc.Shutdown()

	// Seed active VideoCore playback state via the real client event path.
	statePayload, err := json.Marshal(map[string]interface{}{
		"state": videocore.PlaybackState{
			ClientId: "client-1",
			PlaybackInfo: &videocore.VideoPlaybackInfo{
				Id:           "pb-1",
				PlaybackType: videocore.PlaybackTypeTorrent,
				Episode:      &anime.Episode{EpisodeNumber: 1},
			},
		},
	})
	require.NoError(t, err)
	ws.MockSendClientEvent(&events.WebsocketClientEvent{
		ClientID: "client-1",
		Type:     events.VideoCoreEventType,
		Payload: videocore.ClientEvent{
			ClientId: "client-1",
			Type:     videocore.PlayerEventVideoLoaded,
			Payload:  json.RawMessage(statePayload),
		},
	})
	require.Eventually(t, func() bool {
		_, ok := vc.GetPlaybackState()
		return ok
	}, time.Second, 5*time.Millisecond)
	ws.sent = nil

	manager := &Manager{
		Logger:    logger,
		db:        database,
		videoCore: vc,
	}

	stream := &TorrentStream{
		BaseStream: BaseStream{
			clientId:        "client-1",
			media:           &anilist.BaseAnime{ID: 5001},
			browserPlayback: true,
		},
	}

	// 1. Per-anime DubLanguage filter applies English audio (HLS index 1) + English [Signs] (track 6).
	require.NoError(t, db_bridge.SaveAutoSelectMediaFilter(database, &anime.AutoSelectMediaFilter{
		MediaId:     5001,
		DubLanguage: "en",
	}))
	info1 := testDualAudioPlaybackInfo("pb-1", true)
	manager.applyPreferredTracksOnLoad(stream, info1)

	require.Len(t, ws.sent, 2, "expected set-audio-track and set-subtitle-track commands")
	require.Equal(t, "client-1", ws.sent[0].clientID)
	require.Equal(t, "client-1", ws.sent[1].clientID)
	require.Equal(t, 1, manager.trackState.appliedAudioTrackID)
	require.Equal(t, 6, manager.trackState.appliedSubtitleTrackID)

	// Echoes of applied tracks must not overwrite remembered track preferences.
	manager.handleAudioTrackChanged(stream, info1, 1)
	manager.handleSubtitleTrackChanged(stream, info1, 6)
	saved, err := db_bridge.GetMediaTrackPreference(database, 5001)
	require.NoError(t, err)
	require.True(t, saved.IsEmpty(), "server-applied echo should not persist a manual override")

	// 2. Manual switch on web to Japanese audio (HLS index 0) and English Full subs (track 4) IS remembered.
	manager.handleAudioTrackChanged(stream, info1, 0)
	manager.handleSubtitleTrackChanged(stream, info1, 4)

	saved, err = db_bridge.GetMediaTrackPreference(database, 5001)
	require.NoError(t, err)
	require.Equal(t, "ja", saved.AudioLanguage)
	require.Equal(t, "en", saved.SubtitleLanguage)
	require.Equal(t, matroska.SubtitleTrackModeFull, saved.SubtitleMode)

	// 3. Turning subtitles off (-1) IS remembered as SubtitleTrackModeOff.
	manager.handleSubtitleTrackChanged(stream, info1, -1)
	saved, err = db_bridge.GetMediaTrackPreference(database, 5001)
	require.NoError(t, err)
	require.Equal(t, matroska.SubtitleTrackModeOff, saved.SubtitleMode)
	require.Equal(t, "", saved.SubtitleLanguage)

	// 4. Starting a fresh episode without any filter ignores the very first initial browser track report.
	stream2 := &TorrentStream{
		BaseStream: BaseStream{
			clientId:        "client-1",
			media:           &anilist.BaseAnime{ID: 6002},
			browserPlayback: false,
		},
	}
	info2 := testDualAudioPlaybackInfo("pb-2", false)
	manager.handleAudioTrackChanged(stream2, info2, 2)    // initial auto-selected Japanese
	manager.handleSubtitleTrackChanged(stream2, info2, 4) // initial auto-selected English Full
	saved2, err := db_bridge.GetMediaTrackPreference(database, 6002)
	require.NoError(t, err)
	require.True(t, saved2.IsEmpty(), "initial auto-selected tracks must not be persisted")

	// User then clicks English audio (track 3) and English [Signs] (track 6).
	manager.handleAudioTrackChanged(stream2, info2, 3)
	manager.handleSubtitleTrackChanged(stream2, info2, 6)
	saved2, err = db_bridge.GetMediaTrackPreference(database, 6002)
	require.NoError(t, err)
	require.Equal(t, "en", saved2.AudioLanguage)
	require.Equal(t, "en", saved2.SubtitleLanguage)
	require.Equal(t, matroska.SubtitleTrackModeSigns, saved2.SubtitleMode)
}
