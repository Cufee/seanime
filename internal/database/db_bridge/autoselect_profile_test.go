package db_bridge

import (
	"seanime/internal/database/db"
	"seanime/internal/library/anime"
	"seanime/internal/util"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAutoSelectMediaFilterCRUDAndResolve(t *testing.T) {
	database, err := db.NewDatabase(t.TempDir(), "test-autoselect-media-filter", util.NewLogger())
	require.NoError(t, err)

	// 1. Default behavior when neither global profile nor media filter exists
	resolved := ResolveAutoSelectProfile(database, 101, "1080p")
	assert.Equal(t, []string{"1080p"}, resolved.Resolutions)
	assert.Empty(t, resolved.DubLanguage)
	assert.Equal(t, 0, resolved.MinSeeders)

	// 2. Save per-anime filter without a global profile
	err = SaveAutoSelectMediaFilter(database, &anime.AutoSelectMediaFilter{
		MediaId:                 101,
		DubLanguage:             "en",
		MultipleAudioPreference: anime.AutoSelectPreferenceOnly,
	})
	require.NoError(t, err)

	got, err := GetAutoSelectMediaFilter(database, 101)
	require.NoError(t, err)
	assert.NotZero(t, got.DbID)
	assert.Equal(t, 101, got.MediaId)
	assert.Equal(t, "en", got.DubLanguage)
	assert.Equal(t, anime.AutoSelectPreferenceOnly, got.MultipleAudioPreference)

	// Per-anime filter overlays fallback resolution without changing other anime
	resolved101 := ResolveAutoSelectProfile(database, 101, "1080p")
	assert.Equal(t, []string{"1080p"}, resolved101.Resolutions)
	assert.Equal(t, "en", resolved101.DubLanguage)
	assert.Equal(t, anime.AutoSelectPreferenceOnly, resolved101.MultipleAudioPreference)

	resolvedOther := ResolveAutoSelectProfile(database, 202, "1080p")
	assert.Equal(t, []string{"1080p"}, resolvedOther.Resolutions)
	assert.Empty(t, resolvedOther.DubLanguage)
	assert.Empty(t, resolvedOther.MultipleAudioPreference)

	// 3. Save global profile and verify merge semantics
	err = SaveAutoSelectProfile(database, &anime.AutoSelectProfile{
		Resolutions:             []string{"1080p", "720p"},
		ReleaseGroups:           []string{"SubsPlease"},
		ExcludeTerms:            []string{"CamRip"},
		DubLanguage:             "en",
		MultipleAudioPreference: anime.AutoSelectPreferencePrefer,
		MinSeeders:              10,
	})
	require.NoError(t, err)

	zeroSeeders := 0
	err = SaveAutoSelectMediaFilter(database, &anime.AutoSelectMediaFilter{
		MediaId:       101,
		DubLanguage:   anime.AutoSelectDubLanguageAny,
		ReleaseGroups: []string{"EMBER", "Judas"},
		IncludeTerms:  []string{"Dual Audio, Multi-Audio"},
		ExcludeTerms:  []string{"Hardsub", "camrip"},
		MinSeeders:    &zeroSeeders,
	})
	require.NoError(t, err)

	merged := ResolveAutoSelectProfile(database, 101, "1080p")
	assert.Equal(t, []string{"1080p", "720p"}, merged.Resolutions)
	assert.Equal(t, []string{"EMBER", "Judas"}, merged.ReleaseGroups)
	assert.Equal(t, []string{"Dual Audio, Multi-Audio"}, merged.IncludeTerms)
	assert.Equal(t, []string{"CamRip", "Hardsub"}, merged.ExcludeTerms)
	assert.Empty(t, merged.DubLanguage, `"any" should clear the global dub language`)
	assert.Equal(t, anime.AutoSelectPreferencePrefer, merged.MultipleAudioPreference)
	assert.Equal(t, 0, merged.MinSeeders)

	// Other anime still receives the untouched global profile
	globalOnly := ResolveAutoSelectProfile(database, 202, "1080p")
	assert.Equal(t, "en", globalOnly.DubLanguage)
	assert.Equal(t, []string{"SubsPlease"}, globalOnly.ReleaseGroups)
	assert.Equal(t, 10, globalOnly.MinSeeders)

	// 4. Saving an empty filter deletes the override
	err = SaveAutoSelectMediaFilter(database, &anime.AutoSelectMediaFilter{
		MediaId: 101,
	})
	require.NoError(t, err)

	_, found := FindAutoSelectMediaFilter(database, 101)
	assert.False(t, found)

	afterReset := ResolveAutoSelectProfile(database, 101, "1080p")
	assert.Equal(t, "en", afterReset.DubLanguage)
	assert.Equal(t, []string{"SubsPlease"}, afterReset.ReleaseGroups)
}
