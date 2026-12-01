package anime

import (
	"slices"
	"strings"
)

type (
	AutoSelectProfileRuleConditionAction string

	AutoSelectPreference string

	AutoSelectProfile struct {
		DbID          uint     `json:"dbId"`
		Providers     []string `json:"providers"`     // Ordered list of preferred providers (max 3)
		ReleaseGroups []string `json:"releaseGroups"` // Preferred groups (e.g., ["SubsPlease", "Erai-raws"])
		Resolutions   []string `json:"resolutions"`   // Preferred resolutions (e.g., ["1080p", "720p"])
		IncludeTerms  []string `json:"includeTerms"`  // Required terms; comma-separated entries act as OR alternatives
		ExcludeTerms  []string `json:"excludeTerms"`  // Can exclude terms like "CamRip"
		// Metadata preferences
		DubLanguage             string               `json:"dubLanguage,omitempty"` // Optional dub language filter (e.g., "en", "fr", "es")
		PreferredLanguages      []string             `json:"preferredLanguages"`    // Ordered list, e.g. ["jp", "en"]
		PreferredCodecs         []string             `json:"preferredCodecs"`       // Ordered list, e.g. ["HEVC, x265, H.265", "AVC, x264"]
		PreferredSources        []string             `json:"preferredSources"`      // Ordered list, e.g. ["BDRip, BD RIP", "AT-X"]
		MultipleAudioPreference AutoSelectPreference `json:"multipleAudioPreference"`
		MultipleSubsPreference  AutoSelectPreference `json:"multipleSubsPreference"`
		BatchPreference         AutoSelectPreference `json:"batchPreference"`
		BestReleasePreference   AutoSelectPreference `json:"bestReleasePreference"`

		RequireLanguage bool `json:"requireLanguage"` // Reject if no preferred language is found
		RequireCodec    bool `json:"requireCodec"`    // Reject if no preferred codec is found
		RequireSource   bool `json:"requireSource"`   // Reject if no preferred source is found

		// Thresholds
		MinSeeders int    `json:"minSeeders,omitempty"`
		MinSize    string `json:"minSize,omitempty"`
		MaxSize    string `json:"maxSize,omitempty"`
	}

	// AutoSelectMediaFilter stores optional per-anime overrides on top of the global AutoSelectProfile.
	// Empty fields inherit from the global profile.
	AutoSelectMediaFilter struct {
		DbID                    uint                 `json:"dbId"`
		MediaId                 int                  `json:"mediaId"`
		DubLanguage             string               `json:"dubLanguage,omitempty"` // "" inherits global, "any" clears global dub filter, else language code
		MultipleAudioPreference AutoSelectPreference `json:"multipleAudioPreference,omitempty"`
		MultipleSubsPreference  AutoSelectPreference `json:"multipleSubsPreference,omitempty"`
		BatchPreference         AutoSelectPreference `json:"batchPreference,omitempty"`
		BestReleasePreference   AutoSelectPreference `json:"bestReleasePreference,omitempty"`
		Providers               []string             `json:"providers,omitempty"`
		ReleaseGroups           []string             `json:"releaseGroups,omitempty"`
		Resolutions             []string             `json:"resolutions,omitempty"`
		IncludeTerms            []string             `json:"includeTerms,omitempty"`
		ExcludeTerms            []string             `json:"excludeTerms,omitempty"`
		MinSeeders              *int                 `json:"minSeeders,omitempty"`
		MinSize                 string               `json:"minSize,omitempty"`
		MaxSize                 string               `json:"maxSize,omitempty"`
	}
)

const (
	AutoSelectPreferenceNeutral AutoSelectPreference = "neutral"
	AutoSelectPreferencePrefer  AutoSelectPreference = "prefer"
	AutoSelectPreferenceAvoid   AutoSelectPreference = "avoid"
	AutoSelectPreferenceOnly    AutoSelectPreference = "only"
	AutoSelectPreferenceNever   AutoSelectPreference = "never"

	AutoSelectDubLanguageAny = "any"
)

func cleanNonEmptyStrings(items []string) []string {
	var out []string
	for _, item := range items {
		trimmed := strings.TrimSpace(item)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func (f *AutoSelectMediaFilter) IsEmpty() bool {
	if f == nil {
		return true
	}
	return strings.TrimSpace(f.DubLanguage) == "" &&
		f.MultipleAudioPreference == "" &&
		f.MultipleSubsPreference == "" &&
		f.BatchPreference == "" &&
		f.BestReleasePreference == "" &&
		len(cleanNonEmptyStrings(f.Providers)) == 0 &&
		len(cleanNonEmptyStrings(f.ReleaseGroups)) == 0 &&
		len(cleanNonEmptyStrings(f.Resolutions)) == 0 &&
		len(cleanNonEmptyStrings(f.IncludeTerms)) == 0 &&
		len(cleanNonEmptyStrings(f.ExcludeTerms)) == 0 &&
		f.MinSeeders == nil &&
		strings.TrimSpace(f.MinSize) == "" &&
		strings.TrimSpace(f.MaxSize) == ""
}

// MergeMediaFilter returns a copy of p with any non-empty per-anime overrides applied.
func (p *AutoSelectProfile) MergeMediaFilter(filter *AutoSelectMediaFilter) *AutoSelectProfile {
	var base AutoSelectProfile
	if p != nil {
		base = *p
		base.Providers = slices.Clone(p.Providers)
		base.ReleaseGroups = slices.Clone(p.ReleaseGroups)
		base.Resolutions = slices.Clone(p.Resolutions)
		base.IncludeTerms = slices.Clone(p.IncludeTerms)
		base.ExcludeTerms = slices.Clone(p.ExcludeTerms)
		base.PreferredLanguages = slices.Clone(p.PreferredLanguages)
		base.PreferredCodecs = slices.Clone(p.PreferredCodecs)
		base.PreferredSources = slices.Clone(p.PreferredSources)
	}

	if filter == nil || filter.IsEmpty() {
		return &base
	}

	if dub := strings.TrimSpace(filter.DubLanguage); dub != "" {
		if strings.EqualFold(dub, AutoSelectDubLanguageAny) {
			base.DubLanguage = ""
		} else {
			base.DubLanguage = strings.ToLower(dub)
		}
	}

	if filter.MultipleAudioPreference != "" {
		base.MultipleAudioPreference = filter.MultipleAudioPreference
	}
	if filter.MultipleSubsPreference != "" {
		base.MultipleSubsPreference = filter.MultipleSubsPreference
	}
	if filter.BatchPreference != "" {
		base.BatchPreference = filter.BatchPreference
	}
	if filter.BestReleasePreference != "" {
		base.BestReleasePreference = filter.BestReleasePreference
	}

	if providers := cleanNonEmptyStrings(filter.Providers); len(providers) > 0 {
		base.Providers = providers
	}
	if releaseGroups := cleanNonEmptyStrings(filter.ReleaseGroups); len(releaseGroups) > 0 {
		base.ReleaseGroups = releaseGroups
	}
	if resolutions := cleanNonEmptyStrings(filter.Resolutions); len(resolutions) > 0 {
		base.Resolutions = resolutions
	}
	if includeTerms := cleanNonEmptyStrings(filter.IncludeTerms); len(includeTerms) > 0 {
		base.IncludeTerms = includeTerms
	}
	if excludeTerms := cleanNonEmptyStrings(filter.ExcludeTerms); len(excludeTerms) > 0 {
		for _, term := range excludeTerms {
			if !slices.ContainsFunc(base.ExcludeTerms, func(existing string) bool {
				return strings.EqualFold(existing, term)
			}) {
				base.ExcludeTerms = append(base.ExcludeTerms, term)
			}
		}
	}

	if filter.MinSeeders != nil {
		base.MinSeeders = max(0, *filter.MinSeeders)
	}
	if minSize := strings.TrimSpace(filter.MinSize); minSize != "" {
		base.MinSize = minSize
	}
	if maxSize := strings.TrimSpace(filter.MaxSize); maxSize != "" {
		base.MaxSize = maxSize
	}

	return &base
}
