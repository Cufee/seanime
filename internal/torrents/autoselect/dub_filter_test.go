package autoselect

import (
	"context"
	hibiketorrent "seanime/internal/extension/hibike/torrent"
	"seanime/internal/library/anime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAutoSelect_Filter_DubLanguage(t *testing.T) {
	s := newTestAutoSelect()

	subOnly := &hibiketorrent.AnimeTorrent{Name: "[SubsPlease] Solo Leveling - 01 (1080p) [ABCDEF12].mkv", Seeders: 300}
	multiSubsOnly := &hibiketorrent.AnimeTorrent{Name: "[ToonsHub] Solo Leveling - 01 1080p CR WEB-DL AAC2.0 H.264 (Multi-Subs).mkv", Seeders: 250}
	engSubOnly := &hibiketorrent.AnimeTorrent{Name: "[Group] Solo Leveling - 01 [1080p] [English Sub].mkv", Seeders: 100}
	engDualAudio := &hibiketorrent.AnimeTorrent{Name: "[EMBER] Solo Leveling - 01 [1080p] [Dual Audio] [HEVC].mkv", Seeders: 180}
	multiAudio := &hibiketorrent.AnimeTorrent{Name: "[VARYG] Solo Leveling - 01 (CR 1080p WEB-DL) [Multi-Audio] [Multi-Subs].mkv", Seeders: 220}
	engDub := &hibiketorrent.AnimeTorrent{Name: "[Group] Solo Leveling - 01 [1080p] [English Dub].mkv", Seeders: 90}
	unqualifiedDub := &hibiketorrent.AnimeTorrent{Name: "[Group] Solo Leveling - 01 [1080p] [Dubbed].mkv", Seeders: 70}
	frenchVF := &hibiketorrent.AnimeTorrent{Name: "[TeamFR] Solo Leveling - 01 [1080p] [VF].mkv", Seeders: 80}
	frenchVOSTFR := &hibiketorrent.AnimeTorrent{Name: "[TeamFR] Solo Leveling - 01 [1080p] [VOSTFR].mkv", Seeders: 120}
	frenchDualAudio := &hibiketorrent.AnimeTorrent{Name: "[TeamFR] Solo Leveling - 01 [1080p] [Dual Audio] [French].mkv", Seeders: 60}
	spanishLatino := &hibiketorrent.AnimeTorrent{Name: "[TeamES] Solo Leveling - 01 [1080p] [Latino].mkv", Seeders: 75}
	spanishSub := &hibiketorrent.AnimeTorrent{Name: "[TeamES] Solo Leveling - 01 [1080p] [Sub Esp].mkv", Seeders: 75}
	germanDub := &hibiketorrent.AnimeTorrent{Name: "[TeamDE] Solo Leveling - 01 [1080p] [Ger Dub].mkv", Seeders: 65}
	germanSub := &hibiketorrent.AnimeTorrent{Name: "[TeamDE] Solo Leveling - 01 [1080p] [Ger Sub].mkv", Seeders: 65}
	portugueseDub := &hibiketorrent.AnimeTorrent{Name: "[TeamBR] Solo Leveling - 01 [1080p] [Dublado].mkv", Seeders: 55}
	portugueseSub := &hibiketorrent.AnimeTorrent{Name: "[TeamBR] Solo Leveling - 01 [1080p] [Legendado].mkv", Seeders: 55}
	chineseSub := &hibiketorrent.AnimeTorrent{Name: "[TeamCN] Solo Leveling - 01 [1080p] [CHS].mkv", Seeders: 50}

	all := []*hibiketorrent.AnimeTorrent{
		subOnly,
		multiSubsOnly,
		engSubOnly,
		engDualAudio,
		multiAudio,
		engDub,
		unqualifiedDub,
		frenchVF,
		frenchVOSTFR,
		frenchDualAudio,
		spanishLatino,
		spanishSub,
		germanDub,
		germanSub,
		portugueseDub,
		portugueseSub,
		chineseSub,
	}

	tests := []struct {
		name        string
		dubLanguage string
		expected    []string
	}{
		{
			name:        "Empty dub language keeps default behavior",
			dubLanguage: "",
			expected: []string{
				subOnly.Name, multiSubsOnly.Name, engSubOnly.Name, engDualAudio.Name, multiAudio.Name,
				engDub.Name, unqualifiedDub.Name, frenchVF.Name, frenchVOSTFR.Name, frenchDualAudio.Name,
				spanishLatino.Name, spanishSub.Name, germanDub.Name, germanSub.Name,
				portugueseDub.Name, portugueseSub.Name, chineseSub.Name,
			},
		},
		{
			name:        "English dub matches English dub, Dual Audio, and Multi-Audio but rejects subs and non-English dubs",
			dubLanguage: "en",
			expected: []string{
				engDualAudio.Name,
				multiAudio.Name,
				engDub.Name,
				unqualifiedDub.Name,
			},
		},
		{
			name:        "French dub matches VF, French Dual Audio, and Multi-Audio but rejects VOSTFR",
			dubLanguage: "fr",
			expected: []string{
				multiAudio.Name,
				frenchVF.Name,
				frenchDualAudio.Name,
			},
		},
		{
			name:        "Spanish dub matches Latino and Multi-Audio but rejects Sub Esp",
			dubLanguage: "es",
			expected: []string{
				multiAudio.Name,
				spanishLatino.Name,
			},
		},
		{
			name:        "German dub matches Ger Dub and Multi-Audio but rejects Ger Sub",
			dubLanguage: "de",
			expected: []string{
				multiAudio.Name,
				germanDub.Name,
			},
		},
		{
			name:        "Portuguese dub matches Dublado and Multi-Audio but rejects Legendado",
			dubLanguage: "pt",
			expected: []string{
				multiAudio.Name,
				portugueseDub.Name,
			},
		},
		{
			name:        "Chinese dub matches Multi-Audio and rejects CHS subtitle tag",
			dubLanguage: "zh",
			expected: []string{
				multiAudio.Name,
			},
		},
		{
			name:        "Japanese audio keeps subbed, Dual Audio, and Multi-Audio but rejects non-JP dub-only releases",
			dubLanguage: "ja",
			expected: []string{
				subOnly.Name,
				multiSubsOnly.Name,
				engSubOnly.Name,
				engDualAudio.Name,
				multiAudio.Name,
				frenchVOSTFR.Name,
				frenchDualAudio.Name,
				spanishSub.Name,
				germanSub.Name,
				portugueseSub.Name,
				chineseSub.Name,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			filtered := s.filter(all, &anime.AutoSelectProfile{
				DubLanguage: tt.dubLanguage,
			})
			names := make([]string, len(filtered))
			for i, item := range filtered {
				names[i] = item.Name
			}
			assert.ElementsMatch(t, tt.expected, names)
		})
	}
}

func TestAutoSelect_Filter_DubLanguage_TitleWordsDoNotFalsePositive(t *testing.T) {
	s := newTestAutoSelect()

	torrents := []*hibiketorrent.AnimeTorrent{
		{Name: "[SubsPlease] French Kiss - 01 (1080p) [Dual Audio].mkv", Seeders: 100},
		{Name: "[SubsPlease] Dual! Parallel Trouble Adventure - 01 (1080p).mkv", Seeders: 80},
		{Name: "[Group] Dublin Nights - 01 (1080p).mkv", Seeders: 60},
	}

	engFiltered := s.filter(torrents, &anime.AutoSelectProfile{DubLanguage: "en"})
	require.Len(t, engFiltered, 1)
	assert.Equal(t, torrents[0].Name, engFiltered[0].Name)

	frFiltered := s.filter(torrents, &anime.AutoSelectProfile{DubLanguage: "fr"})
	assert.Empty(t, frFiltered)
}

func TestAutoSelect_Sort_ExplicitNonEnglishDubBeatsGenericMultiAudio(t *testing.T) {
	s := newTestAutoSelect()

	multiAudio := &hibiketorrent.AnimeTorrent{
		Name:    "[ToonsHub] Frieren - 01 [1080p] [Multi-Audio].mkv",
		Seeders: 300,
	}
	frenchVF := &hibiketorrent.AnimeTorrent{
		Name:    "[TeamFR] Frieren - 01 [1080p] [VF].mkv",
		Seeders: 40,
	}

	torrents := []*hibiketorrent.AnimeTorrent{multiAudio, frenchVF}
	s.sort(torrents, &anime.AutoSelectProfile{
		Resolutions: []string{"1080p"},
		DubLanguage: "fr",
	})

	assert.Equal(t, frenchVF.Name, torrents[0].Name)
	assert.Equal(t, multiAudio.Name, torrents[1].Name)
}

func TestAutoSelect_MultiAudioAndMultiSubsDoNotCrossContaminate(t *testing.T) {
	s := newTestAutoSelect()

	multiAudioOnly := &hibiketorrent.AnimeTorrent{Name: "[ToonsHub] Show - 01 [1080p] [Multi-Audio].mkv", Seeders: 100}
	engDubOnly := &hibiketorrent.AnimeTorrent{Name: "[Group] Show - 01 [1080p] [English Dub].mkv", Seeders: 90}
	multiSubsOnly := &hibiketorrent.AnimeTorrent{Name: "[Erai-raws] Show - 01 [1080p] [Multi-Subs].mkv", Seeders: 80}

	torrents := []*hibiketorrent.AnimeTorrent{multiAudioOnly, engDubOnly, multiSubsOnly}

	onlyMultiSubs := s.filter(torrents, &anime.AutoSelectProfile{
		MultipleSubsPreference: anime.AutoSelectPreferenceOnly,
	})
	require.Len(t, onlyMultiSubs, 1)
	assert.Equal(t, multiSubsOnly.Name, onlyMultiSubs[0].Name)

	onlyMultiAudio := s.filter(torrents, &anime.AutoSelectProfile{
		MultipleAudioPreference: anime.AutoSelectPreferenceOnly,
	})
	require.Len(t, onlyMultiAudio, 1)
	assert.Equal(t, multiAudioOnly.Name, onlyMultiAudio[0].Name)
}

func TestAutoSelect_Filter_IncludeAndCommaExcludeTerms(t *testing.T) {
	s := newTestAutoSelect()

	torrents := []*hibiketorrent.AnimeTorrent{
		{Name: "[EMBER] Show - 01 [1080p] [Dual Audio] [Uncensored].mkv", Seeders: 100},
		{Name: "[ToonsHub] Show - 01 [1080p] [Multi-Audio] [Uncensored].mkv", Seeders: 90},
		{Name: "[SubsPlease] Show - 01 [1080p] [Uncensored].mkv", Seeders: 80},
		{Name: "[EMBER] Show - 01 [1080p] [Dual Audio] [CamRip].mkv", Seeders: 70},
	}

	filtered := s.filter(torrents, &anime.AutoSelectProfile{
		IncludeTerms: []string{"Dual Audio, Multi-Audio", "Uncensored"},
		ExcludeTerms: []string{"CamRip, Hardsub"},
	})

	require.Len(t, filtered, 2)
	assert.ElementsMatch(t, []string{torrents[0].Name, torrents[1].Name}, []string{filtered[0].Name, filtered[1].Name})
}

func TestSearchFromProvider_FallsBackToNextResolutionWhenFilterRejectsFirst(t *testing.T) {
	media := createTestMedia(t)

	provider := &TestSearchProvider{
		SearchResults: map[string][]*hibiketorrent.AnimeTorrent{
			"1080p": {
				{Name: "[SubsPlease] One Piece - 1000 (1080p).mkv", InfoHash: "sub1080", Seeders: 200},
			},
			"720p": {
				{Name: "[EMBER] One Piece - 1000 [720p] [Dual Audio].mkv", InfoHash: "dub720", Seeders: 80},
			},
		},
		CanSmartSearch: true,
	}

	autoSelect := setupTestAutoSelect(t, provider)
	profile := &anime.AutoSelectProfile{
		Providers:   []string{"fake-provider"},
		Resolutions: []string{"1080p", "720p"},
		DubLanguage: "en",
	}

	torrents, err := autoSelect.searchFromProvider(context.Background(), "fake-provider", media, 1000, false, profile)
	require.NoError(t, err)
	require.Len(t, torrents, 1)
	assert.Equal(t, "dub720", torrents[0].InfoHash)
	assert.Equal(t, 2, provider.SearchCallCount)
}

func TestFindBestTorrent_ReturnsNoTorrentsFoundWhenFiltersRejectAll(t *testing.T) {
	media := createTestMedia(t)

	provider := &TestSearchProvider{
		SearchResults: map[string][]*hibiketorrent.AnimeTorrent{
			"1080p": {
				{Name: "[SubsPlease] One Piece - 1000 (1080p).mkv", InfoHash: "sub1080", Seeders: 200, Provider: "fake-provider"},
			},
		},
		CanSmartSearch: true,
	}

	autoSelect := setupTestAutoSelect(t, provider)
	profile := &anime.AutoSelectProfile{
		Providers:   []string{"fake-provider"},
		Resolutions: []string{"1080p"},
		DubLanguage: "en",
	}

	res, err := autoSelect.FindBestTorrent(
		context.Background(),
		media,
		1000,
		profile,
		SelectionModeTorrent,
		nil,
		nil,
		nil,
	)
	assert.Nil(t, res)
	assert.ErrorIs(t, err, ErrNoTorrentsFound)
}
