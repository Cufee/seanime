package db_bridge

import (
	"seanime/internal/database/db"
	"seanime/internal/library/anime"
	"seanime/internal/matroska"
	"seanime/internal/util"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResolveMediaTrackPreference(t *testing.T) {
	database, err := db.NewDatabase(t.TempDir(), "track-pref-test", util.NewLogger())
	require.NoError(t, err)

	// 1. No filter, no remembered preference -> empty.
	pref := ResolveMediaTrackPreference(database, 1001)
	require.True(t, pref.IsEmpty())

	// 2. Per-anime DubLanguage filter -> resolves audio language from filter.
	require.NoError(t, SaveAutoSelectMediaFilter(database, &anime.AutoSelectMediaFilter{
		MediaId:     1001,
		DubLanguage: "en",
	}))
	pref = ResolveMediaTrackPreference(database, 1001)
	require.Equal(t, "en", pref.AudioLanguage)
	require.Equal(t, matroska.SubtitleTrackModeAuto, pref.SubtitleMode)

	// 3. Remembered web track selection overrides audio and persists subtitle preference.
	require.NoError(t, UpdateMediaTrackAudioPreference(database, 1001, "ja"))
	require.NoError(t, UpdateMediaTrackSubtitlePreference(database, 1001, "en", matroska.SubtitleTrackModeFull))
	pref = ResolveMediaTrackPreference(database, 1001)
	require.Equal(t, "ja", pref.AudioLanguage)
	require.Equal(t, "en", pref.SubtitleLanguage)
	require.Equal(t, matroska.SubtitleTrackModeFull, pref.SubtitleMode)

	// 4. Changing an unrelated search filter field preserves remembered tracks.
	require.NoError(t, SaveAutoSelectMediaFilter(database, &anime.AutoSelectMediaFilter{
		MediaId:       1001,
		DubLanguage:   "en",
		ReleaseGroups: []string{"Judas"},
	}))
	pref = ResolveMediaTrackPreference(database, 1001)
	require.Equal(t, "ja", pref.AudioLanguage)
	require.Equal(t, matroska.SubtitleTrackModeFull, pref.SubtitleMode)

	// 5. Explicitly changing DubLanguage clears stale remembered track overrides.
	require.NoError(t, SaveAutoSelectMediaFilter(database, &anime.AutoSelectMediaFilter{
		MediaId:     1001,
		DubLanguage: "fr",
	}))
	pref = ResolveMediaTrackPreference(database, 1001)
	require.Equal(t, "fr", pref.AudioLanguage)
	require.Equal(t, matroska.SubtitleTrackModeAuto, pref.SubtitleMode)

	// 6. Clearing DubLanguage via "any" clears global dub fallback too.
	require.NoError(t, SaveAutoSelectProfile(database, &anime.AutoSelectProfile{
		DubLanguage: "en",
	}))
	require.NoError(t, SaveAutoSelectMediaFilter(database, &anime.AutoSelectMediaFilter{
		MediaId:     1001,
		DubLanguage: anime.AutoSelectDubLanguageAny,
	}))
	pref = ResolveMediaTrackPreference(database, 1001)
	require.True(t, pref.IsEmpty())
}
