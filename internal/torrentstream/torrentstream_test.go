package torrentstream

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"seanime/internal/api/anilist"
	"seanime/internal/api/metadata_provider"
	"seanime/internal/database/db_bridge"
	"seanime/internal/database/models"
	"seanime/internal/events"
	hibiketorrent "seanime/internal/extension/hibike/torrent"
	"seanime/internal/library/anime"
	"seanime/internal/platforms/platform"
	"seanime/internal/testmocks"
	"seanime/internal/testutil"
	"seanime/internal/util"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
	"github.com/anacrolix/torrent/storage"
	"github.com/samber/mo"
	"github.com/stretchr/testify/require"
)

func TestGetMediaInfoFromOptionsUsesProvidedMedia(t *testing.T) {
	repo, _, _ := newTorrentstreamTestRepository(t)
	media := testmocks.NewBaseAnime(990748023463256, "Custom Source Anime")

	opts := &StartStreamOptions{MediaId: media.ID}
	opts.SetMedia(media)

	got, _, err := repo.GetMediaInfoFromOptions(context.Background(), opts)

	require.NoError(t, err)
	require.Equal(t, media.ID, got.GetID())
	require.Equal(t, media.GetPreferredTitle(), got.GetPreferredTitle())
}

type recordedWSEvent struct {
	clientID string
	event    string
	payload  interface{}
}

type recordingWSEventManager struct {
	*events.MockWSEventManager
	mu     sync.Mutex
	events []recordedWSEvent
}

func newRecordingWSEventManager(t *testing.T) *recordingWSEventManager {
	t.Helper()
	return &recordingWSEventManager{
		MockWSEventManager: events.NewMockWSEventManager(util.NewLogger()),
		events:             make([]recordedWSEvent, 0),
	}
}

func (m *recordingWSEventManager) SendEvent(eventType string, payload interface{}) {
	m.mu.Lock()
	m.events = append(m.events, recordedWSEvent{event: eventType, payload: payload})
	m.mu.Unlock()
	m.MockWSEventManager.SendEvent(eventType, payload)
}

func (m *recordingWSEventManager) SendEventTo(clientID string, eventType string, payload interface{}, noLog ...bool) {
	m.mu.Lock()
	m.events = append(m.events, recordedWSEvent{clientID: clientID, event: eventType, payload: payload})
	m.mu.Unlock()
	m.MockWSEventManager.SendEventTo(clientID, eventType, payload, noLog...)
}

func (m *recordingWSEventManager) snapshot() []recordedWSEvent {
	m.mu.Lock()
	defer m.mu.Unlock()
	ret := make([]recordedWSEvent, len(m.events))
	copy(ret, m.events)
	return ret
}

func newTorrentstreamTestRepository(t *testing.T) (*Repository, *testutil.TestEnv, *recordingWSEventManager) {
	t.Helper()
	metadataProvider := testmocks.NewFakeMetadataProviderBuilder().Build()
	return newTorrentstreamTestRepositoryWithMetadataProvider(t, metadataProvider)
}

func newTorrentstreamTestRepositoryWithMetadataProvider(t *testing.T, metadataProvider metadata_provider.Provider) (*Repository, *testutil.TestEnv, *recordingWSEventManager) {
	t.Helper()
	env := testutil.NewTestEnv(t)
	ws := newRecordingWSEventManager(t)

	repo := NewRepository(&NewRepositoryOptions{
		Logger:              env.Logger(),
		BaseAnimeCache:      anilist.NewBaseAnimeCache(),
		CompleteAnimeCache:  anilist.NewCompleteAnimeCache(),
		PlatformRef:         util.NewRef[platform.Platform](nil),
		MetadataProviderRef: util.NewRef[metadata_provider.Provider](metadataProvider),
		WSEventManager:      ws,
		Database:            env.NewDatabase(""),
	})

	t.Cleanup(func() {
		repo.Shutdown()
	})

	return repo, env, ws
}

func TestHydrateStreamCollectionMergesAniListAndLibraryState(t *testing.T) {
	mediaInLibrary := testmocks.NewBaseAnimeBuilder(1, "Library Show").WithEpisodes(12).Build()
	mediaAlreadyQueued := testmocks.NewBaseAnimeBuilder(2, "Queued Show").WithEpisodes(12).Build()
	unreleasedMedia := testmocks.NewBaseAnimeBuilder(3, "Unreleased Show").WithEpisodes(12).WithStatus(anilist.MediaStatusNotYetReleased).Build()

	fakeMetadata := testmocks.NewFakeMetadataProviderBuilder().
		WithAnimeMetadata(mediaInLibrary.ID, anime.NewAnimeMetadataFromEpisodeCount(mediaInLibrary, []int{1, 2, 3})).
		Build()

	repo, _, _ := newTorrentstreamTestRepositoryWithMetadataProvider(t, fakeMetadata)
	libraryCollection := &anime.LibraryCollection{
		ContinueWatchingList: []*anime.Episode{{
			BaseAnime:       mediaAlreadyQueued,
			ProgressNumber:  1,
			EpisodeNumber:   1,
			DisplayTitle:    "Episode 1",
			EpisodeMetadata: &anime.EpisodeMetadata{},
		}},
		Lists: []*anime.LibraryCollectionList{{
			Status: anilist.MediaListStatusCurrent,
			Entries: []*anime.LibraryCollectionEntry{{
				Media:   mediaInLibrary,
				MediaId: mediaInLibrary.ID,
			}},
		}},
	}

	repo.HydrateStreamCollection(&HydrateStreamCollectionOptions{
		AnimeCollection: &anilist.AnimeCollection{
			MediaListCollection: &anilist.AnimeCollection_MediaListCollection{
				Lists: []*anilist.AnimeCollection_MediaListCollection_Lists{
					newAnimeCollectionList(anilist.MediaListStatusCurrent,
						newAnimeCollectionEntry(mediaInLibrary, 1, anilist.MediaListStatusCurrent),
						newAnimeCollectionEntry(mediaAlreadyQueued, 0, anilist.MediaListStatusCurrent),
						newAnimeCollectionEntry(unreleasedMedia, 0, anilist.MediaListStatusCurrent),
					),
					newAnimeCollectionList(anilist.MediaListStatusRepeating,
						newAnimeCollectionEntry(mediaInLibrary, 1, anilist.MediaListStatusRepeating),
					),
				},
			},
		},
		LibraryCollection:   libraryCollection,
		MetadataProviderRef: util.NewRef[metadata_provider.Provider](fakeMetadata),
	})

	require.NotNil(t, libraryCollection.Stream)
	require.Len(t, libraryCollection.Stream.ContinueWatchingList, 1)
	require.Len(t, libraryCollection.Stream.Anime, 1)
	require.Equal(t, mediaAlreadyQueued.ID, libraryCollection.Stream.Anime[0].ID)
	require.Contains(t, libraryCollection.Stream.ListData, mediaAlreadyQueued.ID)
	require.Equal(t, 0, libraryCollection.Stream.ListData[mediaAlreadyQueued.ID].Progress)
	require.NotContains(t, libraryCollection.Stream.ListData, unreleasedMedia.ID)

	nextEpisode := libraryCollection.Stream.ContinueWatchingList[0]
	require.Equal(t, mediaInLibrary.ID, nextEpisode.BaseAnime.ID)
	require.Equal(t, 2, nextEpisode.EpisodeNumber)
	require.Equal(t, 2, nextEpisode.GetProgressNumber())
	require.Equal(t, "Episode 2", nextEpisode.DisplayTitle)

	require.Equal(t, 1, fakeMetadata.MetadataCalls(mediaInLibrary.ID))
	require.Equal(t, 0, fakeMetadata.MetadataCalls(mediaAlreadyQueued.ID))
	require.Equal(t, 0, fakeMetadata.MetadataCalls(unreleasedMedia.ID))
}

func TestHydrateStreamCollectionFallsBackWhenEpisodeMetadataMissing(t *testing.T) {
	media := testmocks.NewBaseAnimeBuilder(44, "Fallback Show").WithEpisodes(12).WithBannerImage("https://example.com/banner.jpg").Build()
	fakeMetadata := testmocks.NewFakeMetadataProviderBuilder().
		WithAnimeMetadata(media.ID, anime.NewAnimeMetadataFromEpisodeCount(media, []int{1})).
		Build()

	repo, _, _ := newTorrentstreamTestRepositoryWithMetadataProvider(t, fakeMetadata)
	libraryCollection := &anime.LibraryCollection{}

	repo.HydrateStreamCollection(&HydrateStreamCollectionOptions{
		AnimeCollection: &anilist.AnimeCollection{
			MediaListCollection: &anilist.AnimeCollection_MediaListCollection{
				Lists: []*anilist.AnimeCollection_MediaListCollection_Lists{
					newAnimeCollectionList(anilist.MediaListStatusCurrent,
						newAnimeCollectionEntry(media, 1, anilist.MediaListStatusCurrent),
					),
				},
			},
		},
		LibraryCollection:   libraryCollection,
		MetadataProviderRef: util.NewRef[metadata_provider.Provider](fakeMetadata),
	})

	require.NotNil(t, libraryCollection.Stream)
	require.Len(t, libraryCollection.Stream.ContinueWatchingList, 1)
	require.Len(t, libraryCollection.Stream.Anime, 1)

	episode := libraryCollection.Stream.ContinueWatchingList[0]
	require.Equal(t, media.ID, episode.BaseAnime.ID)
	require.Equal(t, 2, episode.EpisodeNumber)
	require.Equal(t, 2, episode.GetProgressNumber())
	require.Equal(t, "Episode 2", episode.DisplayTitle)
	require.Equal(t, media.GetPreferredTitle(), episode.EpisodeTitle)
	require.NotNil(t, episode.EpisodeMetadata)
	require.Equal(t, media.GetBannerImageSafe(), episode.EpisodeMetadata.Image)
	require.True(t, episode.IsInvalid)

	require.Contains(t, libraryCollection.Stream.ListData, media.ID)
	require.Equal(t, 1, libraryCollection.Stream.ListData[media.ID].Progress)
	require.Equal(t, 1, fakeMetadata.MetadataCalls(media.ID))
}

func TestRepositoryDefaultsAndSettingsGuards(t *testing.T) {
	repo, _, _ := newTorrentstreamTestRepository(t)

	require.False(t, repo.IsEnabled())
	require.EqualError(t, repo.FailIfNoSettings(), "torrentstream: no settings provided, the module is dormant")
	require.Equal(t, repo.getDefaultDownloadPath(), repo.GetDownloadDir())

	previous, ok := repo.GetPreviousStreamOptions()
	require.False(t, ok)
	require.Nil(t, previous)

	expected := &StartStreamOptions{MediaId: 10, EpisodeNumber: 3, AniDBEpisode: "3"}
	repo.previousStreamOptions = mo.Some(expected)

	previous, ok = repo.GetPreviousStreamOptions()
	require.True(t, ok)
	require.Same(t, expected, previous)

	repo.settings = mo.Some(Settings{
		TorrentstreamSettings: models.TorrentstreamSettings{
			Enabled:     true,
			DownloadDir: "/custom/downloads",
		},
		Host: "127.0.0.1",
		Port: 43210,
	})

	require.True(t, repo.IsEnabled())
	require.NoError(t, repo.FailIfNoSettings())
	require.Equal(t, "/custom/downloads", repo.GetDownloadDir())
}

func TestStreamOptionsMatchAllowsImplicitFileIndex(t *testing.T) {
	fileIndex := 3
	prepared := &StartStreamOptions{MediaId: 10, EpisodeNumber: 4, AniDBEpisode: "4", FileIndex: &fileIndex}
	request := &StartStreamOptions{MediaId: 10, EpisodeNumber: 4, AniDBEpisode: "4"}

	require.True(t, streamOptionsMatch(request, prepared))
	require.True(t, streamOptionsMatch(prepared, request))
}

func TestStreamOptionsMatchRejectsExplicitDifferentFileIndex(t *testing.T) {
	preparedIndex := 3
	requestIndex := 4
	prepared := &StartStreamOptions{MediaId: 10, EpisodeNumber: 4, AniDBEpisode: "4", FileIndex: &preparedIndex}
	request := &StartStreamOptions{MediaId: 10, EpisodeNumber: 4, AniDBEpisode: "4", FileIndex: &requestIndex}

	require.False(t, streamOptionsMatch(request, prepared))
}

func TestInitModulesRejectsNilSettingsAndDisablesModule(t *testing.T) {
	repo, _, _ := newTorrentstreamTestRepository(t)

	err := repo.InitModules(nil, "127.0.0.1", 8080)
	require.EqualError(t, err, "torrentstream: Cannot initialize module, no settings provided")
	require.True(t, repo.settings.IsAbsent())

	err = repo.InitModules(&models.TorrentstreamSettings{Enabled: false}, "127.0.0.1", 8080)
	require.NoError(t, err)
	require.True(t, repo.settings.IsAbsent())
	require.False(t, repo.IsEnabled())
}

func TestSendStateEvent(t *testing.T) {
	repo, _, ws := newTorrentstreamTestRepository(t)

	repo.sendStateEvent(eventLoading, TLSStateSearchingTorrents)
	repo.sendStateEvent(eventTorrentLoaded)

	eventsSnapshot := ws.snapshot()
	require.Len(t, eventsSnapshot, 2)
	require.Equal(t, events.TorrentStreamState, eventsSnapshot[0].event)
	require.Equal(t, events.TorrentStreamState, eventsSnapshot[1].event)

	firstPayload := decodePayloadMap(t, eventsSnapshot[0].payload)
	require.Equal(t, eventLoading, firstPayload["state"])
	require.Equal(t, string(TLSStateSearchingTorrents), firstPayload["data"])

	secondPayload := decodePayloadMap(t, eventsSnapshot[1].payload)
	require.Equal(t, eventTorrentLoaded, secondPayload["state"])
	require.Nil(t, secondPayload["data"])
}

func TestGetBatchHistoryReturnsEmptyWhenMissing(t *testing.T) {
	repo, _, _ := newTorrentstreamTestRepository(t)

	history := repo.GetBatchHistory(404)

	require.NotNil(t, history)
	require.Nil(t, history.Torrent)
	require.Nil(t, history.Metadata)
	require.Nil(t, history.BatchEpisodeFiles)
}

func TestAddBatchHistoryPersistsAndInvalidatesQueries(t *testing.T) {
	repo, _, ws := newTorrentstreamTestRepository(t)
	torrent := &hibiketorrent.AnimeTorrent{
		Provider: "provider",
		Name:     "[Seanime] Example Show - 01-12 (1080p).mkv",
		InfoHash: "hash-1",
		IsBatch:  true,
	}
	files := &hibiketorrent.BatchEpisodeFiles{
		Current:              0,
		CurrentEpisodeNumber: 1,
		CurrentAniDBEpisode:  "1",
		Files: []*hibiketorrent.AnimeTorrentFile{{
			Index: 0,
			Path:  "/downloads/[Seanime] Example Show - 01.mkv",
			Name:  "[Seanime] Example Show - 01.mkv",
		}},
	}

	repo.AddBatchHistory(100, torrent, files)

	require.Eventually(t, func() bool {
		got := repo.GetBatchHistory(100)
		return got.Torrent != nil && got.Torrent.InfoHash == "hash-1"
	}, 2*time.Second, 20*time.Millisecond)

	history := repo.GetBatchHistory(100)
	require.NotNil(t, history.Torrent)
	require.Equal(t, torrent.InfoHash, history.Torrent.InfoHash)
	require.NotNil(t, history.Metadata)
	require.Equal(t, "Seanime", history.Metadata.ReleaseGroup)
	require.NotNil(t, history.BatchEpisodeFiles)
	require.Equal(t, 1, history.BatchEpisodeFiles.CurrentEpisodeNumber)

	require.Eventually(t, func() bool {
		for _, event := range ws.snapshot() {
			if event.event != events.InvalidateQueries {
				continue
			}
			payload, ok := event.payload.([]string)
			if ok && len(payload) == 1 && payload[0] == events.GetTorrentstreamBatchHistoryEndpoint {
				return true
			}
		}
		return false
	}, 2*time.Second, 20*time.Millisecond)
}

func TestAddBatchHistoryUpdatesExistingRecord(t *testing.T) {
	repo, _, _ := newTorrentstreamTestRepository(t)

	repo.AddBatchHistory(101, &hibiketorrent.AnimeTorrent{
		Name:     "[Seanime] Example Show - 01-12 (1080p).mkv",
		InfoHash: "old-hash",
	}, nil)
	require.Eventually(t, func() bool {
		got := repo.GetBatchHistory(101)
		return got.Torrent != nil && got.Torrent.InfoHash == "old-hash"
	}, 2*time.Second, 20*time.Millisecond)

	updatedFiles := &hibiketorrent.BatchEpisodeFiles{CurrentEpisodeNumber: 5, CurrentAniDBEpisode: "5"}
	repo.AddBatchHistory(101, &hibiketorrent.AnimeTorrent{
		Name:     "[Seanime] Example Show - 05 (1080p).mkv",
		InfoHash: "new-hash",
	}, updatedFiles)

	require.Eventually(t, func() bool {
		got := repo.GetBatchHistory(101)
		return got.Torrent != nil && got.Torrent.InfoHash == "new-hash"
	}, 2*time.Second, 20*time.Millisecond)

	history := repo.GetBatchHistory(101)
	require.Equal(t, "new-hash", history.Torrent.InfoHash)
	require.NotNil(t, history.BatchEpisodeFiles)
	require.Equal(t, 5, history.BatchEpisodeFiles.CurrentEpisodeNumber)
	require.Equal(t, "5", history.BatchEpisodeFiles.CurrentAniDBEpisode)
}

func TestDeleteBatchHistoryRemovesRecordAndInvalidatesQueries(t *testing.T) {
	repo, _, ws := newTorrentstreamTestRepository(t)

	repo.AddBatchHistory(102, &hibiketorrent.AnimeTorrent{
		Name:     "[Seanime] Example Show - 01-12 (1080p).mkv",
		InfoHash: "hash-delete",
		IsBatch:  true,
	}, &hibiketorrent.BatchEpisodeFiles{CurrentEpisodeNumber: 1, CurrentAniDBEpisode: "1"})

	require.Eventually(t, func() bool {
		got := repo.GetBatchHistory(102)
		return got.Torrent != nil && got.Torrent.InfoHash == "hash-delete"
	}, 2*time.Second, 20*time.Millisecond)

	repo.DeleteBatchHistory(102)

	require.Eventually(t, func() bool {
		got := repo.GetBatchHistory(102)
		return got.Torrent == nil && got.Metadata == nil && got.BatchEpisodeFiles == nil
	}, 2*time.Second, 20*time.Millisecond)

	require.Eventually(t, func() bool {
		count := 0
		for _, event := range ws.snapshot() {
			if event.event != events.InvalidateQueries {
				continue
			}
			payload, ok := event.payload.([]string)
			if ok && len(payload) == 1 && payload[0] == events.GetTorrentstreamBatchHistoryEndpoint {
				count++
			}
		}
		return count >= 2
	}, 2*time.Second, 20*time.Millisecond)
}

func decodePayloadMap(t *testing.T, payload interface{}) map[string]interface{} {
	t.Helper()
	bytes, err := json.Marshal(payload)
	require.NoError(t, err)

	ret := make(map[string]interface{})
	require.NoError(t, json.Unmarshal(bytes, &ret))
	return ret
}

func newAnimeCollectionList(status anilist.MediaListStatus, entries ...*anilist.AnimeCollection_MediaListCollection_Lists_Entries) *anilist.AnimeCollection_MediaListCollection_Lists {
	return &anilist.AnimeCollection_MediaListCollection_Lists{
		Status:       &status,
		Name:         new(string(status)),
		IsCustomList: new(false),
		Entries:      entries,
	}
}

func newAnimeCollectionEntry(media *anilist.BaseAnime, progress int, status anilist.MediaListStatus) *anilist.AnimeCollection_MediaListCollection_Lists_Entries {
	return &anilist.AnimeCollection_MediaListCollection_Lists_Entries{
		Media:    media,
		Progress: &progress,
		Score:    new(8.5),
		Repeat:   new(0),
		Status:   &status,
	}
}

func newLoopbackMultiFileTorrent(t *testing.T, pieceLen int64, files map[string][]byte) (*torrent.Client, *torrent.Torrent, *torrent.Client, *torrent.Torrent) {
	t.Helper()

	seedDir := t.TempDir()
	leechDir := t.TempDir()

	var fileInfos []metainfo.FileInfo
	var combined bytes.Buffer
	// Deterministic order
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	for i := 0; i < len(names); i++ {
		for j := i + 1; j < len(names); j++ {
			if names[j] < names[i] {
				names[i], names[j] = names[j], names[i]
			}
		}
	}

	rootName := "TestBatch"
	for _, name := range names {
		data := files[name]
		fullPath := filepath.Join(seedDir, rootName, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(fullPath), 0o755))
		require.NoError(t, os.WriteFile(fullPath, data, 0o644))
		fileInfos = append(fileInfos, metainfo.FileInfo{
			Length: int64(len(data)),
			Path:   []string{name},
		})
		combined.Write(data)
	}

	info := metainfo.Info{
		Name:        rootName,
		PieceLength: pieceLen,
		Files:       fileInfos,
	}
	err := info.GeneratePieces(func(fi metainfo.FileInfo) (io.ReadCloser, error) {
		return os.Open(filepath.Join(seedDir, rootName, filepath.Join(fi.Path...)))
	})
	require.NoError(t, err)
	infoBytes, err := bencode.Marshal(info)
	require.NoError(t, err)
	mi := &metainfo.MetaInfo{InfoBytes: infoBytes}

	seedCfg := torrent.TestingConfig(t)
	seedCfg.Seed = true
	seedCfg.NoDHT = true
	seedCfg.DisableUTP = true
	seedCfg.DisableIPv6 = true
	seedCfg.MaxAllocPeerRequestDataPerConn = 1 << 20
	seedCfg.DefaultStorage = storage.NewFile(seedDir)
	seeder, err := torrent.NewClient(seedCfg)
	require.NoError(t, err)
	t.Cleanup(func() { seeder.Close() })

	seedTor, err := seeder.AddTorrent(mi)
	require.NoError(t, err)
	<-seedTor.GotInfo()
	seedTor.VerifyData()
	require.Eventually(t, func() bool {
		return seedTor.BytesCompleted() == seedTor.Length()
	}, 5*time.Second, 10*time.Millisecond)

	leechCfg := torrent.TestingConfig(t)
	leechCfg.NoDHT = true
	leechCfg.DisableUTP = true
	leechCfg.DisableIPv6 = true
	leechCfg.MaxAllocPeerRequestDataPerConn = 1 << 20
	leechCfg.DefaultStorage = storage.NewFile(leechDir)
	leecher, err := torrent.NewClient(leechCfg)
	require.NoError(t, err)
	t.Cleanup(func() { leecher.Close() })

	leechTor, err := leecher.AddTorrent(mi)
	require.NoError(t, err)
	<-leechTor.GotInfo()
	require.Eventually(t, func() bool {
		return leechTor.Piece(0).State().Ok && leechTor.Piece(leechTor.NumPieces()-1).State().Ok
	}, 2*time.Second, 5*time.Millisecond)

	return seeder, seedTor, leecher, leechTor
}

func TestReadyToStreamRequiresTrailingMKVPieceAndEliminatesEOFStall(t *testing.T) {
	const pieceLen = int64(256 * 1024) // 256 KiB
	ep1 := make([]byte, pieceLen*12)   // 3 MiB (12 pieces)
	_, err := rand.Read(ep1)
	require.NoError(t, err)

	seeder, _, leecher, leechTor := newLoopbackMultiFileTorrent(t, pieceLen, map[string][]byte{
		"Show - 01.mkv": ep1,
	})

	repo, _, _ := newTorrentstreamTestRepository(t)
	repo.client.torrentClient = mo.Some(leecher)
	repo.client.currentTorrent = mo.Some(leechTor)
	file := leechTor.Files()[0]
	repo.client.currentFile = mo.Some(file)

	// Before any pieces arrive, not ready.
	require.False(t, repo.client.readyToStream())

	// Apply our startup prioritization (head + tail at PiecePriorityNow) and connect loopback seeder.
	file.Download()
	repo.setPriorityDownloadStrategy(leechTor, file)
	leechTor.AddClientPeer(seeder)

	waitCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	startReady := time.Now()
	_, waitErr := repo.waitForReadyToStream(waitCtx, "", false, startReady)
	readyElapsed := time.Since(startReady)
	require.NoError(t, waitErr)
	require.True(t, repo.client.readyToStream())

	// Both first pieces AND final MKV piece must be complete before stream URL is sent.
	require.True(t, leechTor.Piece(0).State().Complete)
	require.True(t, leechTor.Piece(1).State().Complete)
	require.True(t, leechTor.Piece(11).State().Complete)

	// Measure HTTP Range latency for libmpv's immediate head + EOF Cues probe.
	srv := httptest.NewServer(repo.handler)
	t.Cleanup(srv.Close)

	req, err := http.NewRequest(http.MethodGet, srv.URL+"/stream/Show%20-%2001.mkv", nil)
	require.NoError(t, err)
	eofOffset := len(ep1) - 65536
	req.Header.Set("Range", "bytes="+strconv.Itoa(eofOffset)+"-")

	eofStart := time.Now()
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	eofElapsed := time.Since(eofStart)

	require.NoError(t, err)
	require.Equal(t, http.StatusPartialContent, resp.StatusCode)
	require.Equal(t, ep1[eofOffset:], body)
	require.Less(t, eofElapsed, 250*time.Millisecond, "EOF range probe should serve immediately (ready=%v, eof=%v)", readyElapsed, eofElapsed)
	t.Logf("Loopback MKV readiness=%v, EOF Cues range latency=%v", readyElapsed, eofElapsed)
}

func TestActiveBatchReuseRespectsDubFilterChangeAndPreloadPreservesActiveFile(t *testing.T) {
	const pieceLen = int64(256 * 1024)
	ep1 := bytes.Repeat([]byte("A"), int(pieceLen*6))
	ep2 := bytes.Repeat([]byte("B"), int(pieceLen*6))

	_, _, leecher, leechTor := newLoopbackMultiFileTorrent(t, pieceLen, map[string][]byte{
		"[SubsPlease] Demo Show - 01 (1080p).mkv": ep1,
		"[SubsPlease] Demo Show - 02 (1080p).mkv": ep2,
	})

	media := testmocks.NewBaseAnimeBuilder(4242, "Demo Show").WithEpisodes(12).Build()
	fakeMetadata := testmocks.NewFakeMetadataProviderBuilder().
		WithAnimeMetadata(media.ID, anime.NewAnimeMetadataFromEpisodeCount(media, []int{1, 2, 3})).
		Build()

	repo, _, _ := newTorrentstreamTestRepositoryWithMetadataProvider(t, fakeMetadata)
	repo.platformRef.Set(testmocks.NewFakePlatformBuilder().WithAnime(media).Build())
	repo.settings = mo.Some(Settings{
		TorrentstreamSettings: models.TorrentstreamSettings{
			Enabled:             true,
			AutoSelect:          true,
			PreferredResolution: "1080p",
			PreloadNextStream:   true,
			DownloadDir:         t.TempDir(),
		},
	})
	repo.client.torrentClient = mo.Some(leecher)
	repo.client.currentTorrent = mo.Some(leechTor)
	repo.client.currentFile = mo.Some(leechTor.Files()[0])
	leechTor.Files()[0].Download()
	repo.setPriorityDownloadStrategy(leechTor, leechTor.Files()[0])

	origTorrent := &hibiketorrent.AnimeTorrent{
		Name:     "[SubsPlease] Demo Show - 01-12 (1080p) (Batch)",
		InfoHash: leechTor.InfoHash().HexString(),
		IsBatch:  true,
		Seeders:  100,
	}

	profileDefault := db_bridge.ResolveAutoSelectProfile(repo.db, media.ID, "1080p")
	repo.recordAutoSelectedBatch(media.ID, profileDefault, leechTor, origTorrent)

	// 1. Consecutive episode with unchanged profile reuses active batch immediately (0 provider searches).
	reused, ok := repo.tryReuseActiveBatch(media.ToCompleteAnime(), "2", 2, profileDefault, true)
	require.True(t, ok)
	require.NotNil(t, reused)
	require.Equal(t, leechTor.Files()[1].Path(), reused.File.Path())
	// Preload on the same batch torrent must NOT deprioritize active Ep 1!
	require.NotEqual(t, torrent.PiecePriorityNone, leechTor.Piece(0).State().Priority)
	// Preloaded Ep 2 prioritizes its head & tail, leaving middle pieces unselected.
	ep2FirstPiece := int(leechTor.Files()[1].Offset() / pieceLen)
	ep2LastPiece := int((leechTor.Files()[1].Offset() + leechTor.Files()[1].Length() - 1) / pieceLen)
	require.Equal(t, torrent.PiecePriorityReadahead, leechTor.Piece(ep2FirstPiece).State().Priority)
	require.Equal(t, torrent.PiecePriorityReadahead, leechTor.Piece(ep2LastPiece).State().Priority)

	// 2. Enabling per-anime English dub filter MUST invalidate active-batch reuse for Japanese-only batch.
	err := db_bridge.SaveAutoSelectMediaFilter(repo.db, &anime.AutoSelectMediaFilter{
		MediaId:     media.ID,
		DubLanguage: "en",
	})
	require.NoError(t, err)
	profileEnDub := db_bridge.ResolveAutoSelectProfile(repo.db, media.ID, "1080p")
	reusedAfterDub, okAfterDub := repo.tryReuseActiveBatch(media.ToCompleteAnime(), "2", 2, profileEnDub, false)
	require.False(t, okAfterDub)
	require.Nil(t, reusedAfterDub)
}
