package autoselect

import (
	"strings"
)

type dubLanguageSpec struct {
	code             string
	explicitDubTerms []string
	subOnlyTerms     []string
	langTags         []string
	allowBareLangTag bool
}

var dubLanguageSpecs = map[string]dubLanguageSpec{
	"en": {
		code: "en",
		explicitDubTerms: []string{
			"english dub", "english-dub", "eng dub", "eng-dub", "en dub", "en-dub",
			"english audio", "eng audio", "en audio", "audio eng", "audio english",
			"en/jp", "en+jp", "eng/jpn", "eng+jpn", "eng/jap", "jp/en", "jpn/eng", "jpn+eng", "jap/eng",
			"dual eng", "eng dual", "english dual", "dual-audio eng", "dual audio eng",
		},
		subOnlyTerms: []string{
			"english sub", "english subs", "english-sub", "english-subs",
			"eng sub", "eng subs", "eng-sub", "eng-subs",
			"en sub", "en subs", "en-sub", "en-subs",
			"sub eng", "subs eng", "sub english", "subs english",
		},
		langTags:         []string{"english", "eng", "en"},
		allowBareLangTag: false,
	},
	"fr": {
		code: "fr",
		explicitDubTerms: []string{
			"vf", "vff", "vfq", "vfi",
			"french dub", "french-dub", "fr dub", "fr-dub", "fre dub", "fre-dub",
			"french audio", "fr audio", "audio fr", "audio french",
			"fr/jp", "fr/jpn", "jp/fr", "jpn/fr", "dual fr", "dual-fr",
		},
		subOnlyTerms: []string{
			"vostfr", "vost-fr", "vost fr",
			"french sub", "french subs", "french-sub", "french-subs",
			"fr sub", "fr subs", "fr-sub", "fr-subs",
			"sub fr", "subs fr", "sub french", "subs french",
		},
		langTags:         []string{"french", "fr", "fre", "fra"},
		allowBareLangTag: true,
	},
	"es": {
		code: "es",
		explicitDubTerms: []string{
			"latino", "audio latino", "castellano", "dual latino",
			"spanish dub", "spanish-dub", "esp dub", "esp-dub", "spa dub", "spa-dub", "es dub", "es-dub",
			"spanish audio", "esp audio", "spa audio", "audio esp", "audio spa", "audio es", "audio spanish",
			"spa-la", "sp-la", "esp-la", "es-la",
		},
		subOnlyTerms: []string{
			"sub esp", "subs esp", "sub spa", "subs spa", "sub es", "sub spanish", "subs spanish",
			"esp sub", "esp subs", "esp-sub", "spa sub", "spa subs", "es sub",
			"spanish sub", "spanish subs", "spanish-sub", "sub latino", "latino sub",
		},
		langTags:         []string{"spanish", "espanol", "español", "esp", "spa", "es"},
		allowBareLangTag: true,
	},
	"de": {
		code: "de",
		explicitDubTerms: []string{
			"ger dub", "ger-dub", "german dub", "german-dub", "deutsch dub", "deutsch-dub", "de dub", "de-dub",
			"german audio", "ger audio", "deutsch audio", "audio ger", "audio de", "audio german",
			"ger/jpn", "ger/jp", "jpn/ger", "jp/ger",
		},
		subOnlyTerms: []string{
			"ger sub", "ger subs", "ger-sub", "german sub", "german subs", "german-sub",
			"deutsch sub", "deutsch subs", "de sub", "de subs",
			"sub ger", "sub de", "sub german", "sub deutsch",
		},
		langTags:         []string{"german", "deutsch", "ger", "deu"},
		allowBareLangTag: true,
	},
	"it": {
		code: "it",
		explicitDubTerms: []string{
			"ita dub", "ita-dub", "italian dub", "italian-dub", "it dub", "it-dub",
			"italian audio", "ita audio", "audio ita", "audio it", "audio italian",
			"ita/jpn", "ita/jp", "jpn/ita", "jp/ita",
		},
		subOnlyTerms: []string{
			"sub ita", "subs ita", "sub it", "sub italian", "subs italian",
			"ita sub", "ita subs", "ita-sub", "it sub", "italian sub", "italian subs",
		},
		langTags:         []string{"italian", "italiano", "ita"},
		allowBareLangTag: true,
	},
	"pt": {
		code: "pt",
		explicitDubTerms: []string{
			"dublado", "pt-br dub", "ptbr dub", "portuguese dub", "portuguese-dub", "pt dub", "pt-dub", "portugues dub",
			"pt-br audio", "portuguese audio", "audio pt-br", "audio pt", "audio portuguese",
		},
		subOnlyTerms: []string{
			"legendado",
			"pt-br sub", "pt-br subs", "ptbr sub", "ptbr subs",
			"sub pt-br", "sub pt", "portuguese sub", "portuguese subs",
		},
		langTags:         []string{"pt-br", "ptbr", "por-br", "portuguese", "portugues", "português"},
		allowBareLangTag: true,
	},
	"ru": {
		code: "ru",
		explicitDubTerms: []string{
			"rus dub", "rus-dub", "russian dub", "russian-dub", "ru dub", "ru-dub", "dub rus",
			"russian audio", "rus audio", "audio rus", "audio ru", "audio russian",
		},
		subOnlyTerms: []string{
			"rus sub", "rus subs", "rus-sub", "ru sub", "ru subs",
			"russian sub", "russian subs", "sub rus", "sub ru", "sub russian",
		},
		langTags:         []string{"russian", "rus", "ru"},
		allowBareLangTag: true,
	},
	"zh": {
		code: "zh",
		explicitDubTerms: []string{
			"chinese dub", "chinese-dub", "mandarin dub", "cantonese dub", "zh dub", "cn dub", "chi dub",
			"chinese audio", "mandarin audio", "cantonese audio", "audio zh", "audio cn", "audio chinese",
		},
		subOnlyTerms: []string{
			"chs", "cht", "chinese sub", "chinese subs", "cn sub", "zh sub", "sub cn", "sub zh",
		},
		langTags:         []string{"chinese", "mandarin", "cantonese"},
		allowBareLangTag: false,
	},
	"ko": {
		code: "ko",
		explicitDubTerms: []string{
			"korean dub", "korean-dub", "kor dub", "kor-dub", "ko dub", "ko-dub",
			"korean audio", "kor audio", "audio kor", "audio ko", "audio korean",
		},
		subOnlyTerms: []string{
			"kor sub", "kor subs", "ko sub", "ko subs",
			"korean sub", "korean subs", "sub kor", "sub ko", "sub korean",
		},
		langTags:         []string{"korean", "kor"},
		allowBareLangTag: true,
	},
}

func normalizeDubLanguage(lang string) string {
	switch strings.ToLower(strings.TrimSpace(lang)) {
	case "", "any":
		return ""
	case "en", "eng", "english":
		return "en"
	case "ja", "jp", "jpn", "jap", "japanese":
		return "ja"
	case "fr", "fre", "fra", "french", "vf":
		return "fr"
	case "es", "esp", "spa", "spanish", "espanol", "español", "latino", "castellano":
		return "es"
	case "de", "ger", "deu", "german", "deutsch":
		return "de"
	case "it", "ita", "italian", "italiano":
		return "it"
	case "pt", "por", "pt-br", "ptbr", "portuguese", "portugues", "português":
		return "pt"
	case "ru", "rus", "russian":
		return "ru"
	case "zh", "cn", "chi", "chinese", "mandarin", "cantonese":
		return "zh"
	case "ko", "kor", "korean":
		return "ko"
	default:
		return strings.ToLower(strings.TrimSpace(lang))
	}
}

func containsAnyBoundedTerm(lowerValue string, terms []string) bool {
	for _, term := range terms {
		if containsBoundedTerm(lowerValue, term) {
			return true
		}
	}
	return false
}

func containsEnclosedTerm(lowerValue string, term string) bool {
	return strings.Contains(lowerValue, "["+term+"]") ||
		strings.Contains(lowerValue, "("+term+")")
}

func hasMultiAudioTag(c *candidate) bool {
	for _, s := range c.parsed.AudioTerm {
		if strings.Contains(strings.ToLower(s), "multi") {
			return true
		}
	}
	for _, s := range c.parsed.Subtitles {
		lower := strings.ToLower(s)
		if strings.Contains(lower, "multi") && strings.Contains(lower, "audio") {
			return true
		}
	}
	return containsAnyBoundedTerm(c.lowerName, []string{
		"multi-audio", "multi audio", "multi.audio", "multiaudio", "multi-audios", "multi audios",
		"multi-dub", "multi dub", "multidub",
		"triple audio", "triple-audio", "triple.audio",
		"quad audio", "quad-audio",
	})
}

func hasDualAudioTag(c *candidate) bool {
	for _, s := range c.parsed.AudioTerm {
		if strings.Contains(strings.ToLower(s), "dual") {
			return true
		}
	}
	if containsAnyBoundedTerm(c.lowerName, []string{
		"dual-audio", "dual audio", "dual.audio", "dualaudio",
		"dual-dub", "dual dub", "dual-lang", "dual lang",
	}) {
		return true
	}
	return containsEnclosedTerm(c.lowerName, "dual")
}

func hasMultipleAudio(c *candidate) bool {
	return hasMultiAudioTag(c) || hasDualAudioTag(c)
}

func hasMultipleSubs(c *candidate) bool {
	for _, s := range c.parsed.Subtitles {
		lower := strings.ToLower(s)
		if (strings.Contains(lower, "multi") || strings.Contains(lower, "multiple")) && strings.Contains(lower, "sub") {
			return true
		}
	}
	return containsAnyBoundedTerm(c.lowerName, []string{
		"multi-sub", "multi-subs", "multi sub", "multi subs", "multi.sub", "multi.subs", "multi_sub", "multi_subs",
		"multisub", "multisubs",
		"multiple subtitle", "multiple subtitles", "multiple-subtitle", "multiple-subtitles",
	})
}

func hasGenericDubTag(c *candidate) bool {
	for _, s := range c.parsed.Subtitles {
		lower := strings.ToLower(s)
		if lower == "dub" || lower == "dubbed" {
			return true
		}
	}
	return containsAnyBoundedTerm(c.lowerName, []string{"dub", "dubbed"})
}

func hasJapaneseAudioTag(c *candidate) bool {
	for _, lang := range c.parsed.Language {
		switch strings.ToLower(lang) {
		case "jp", "jpn", "jap", "japanese":
			return true
		}
	}
	return containsAnyBoundedTerm(c.lowerName, []string{
		"japanese", "jpn", "jp audio", "jpn audio", "japanese audio", "vostfr", "vost",
	})
}

// extractMetadataText returns the lowercase metadata portions of a torrent name
// (bracketed/parenthesized tags excluding a leading release group, plus trailing
// unbracketed metadata after resolution/episode/title), avoiding false matches on
// words that appear inside the anime title or release group name.
func extractMetadataText(c *candidate) string {
	lower := c.lowerName
	if lower == "" {
		return ""
	}

	var parts []string

	// Skip a leading [ReleaseGroup] prefix.
	scanStart := 0
	if strings.HasPrefix(lower, "[") {
		if closeIdx := strings.IndexByte(lower, ']'); closeIdx != -1 {
			scanStart = closeIdx + 1
		}
	}

	// Collect all [...] and (...) segments after the leading release group.
	for i := scanStart; i < len(lower); i++ {
		var closeCh byte
		switch lower[i] {
		case '[':
			closeCh = ']'
		case '(':
			closeCh = ')'
		default:
			continue
		}
		if end := strings.IndexByte(lower[i+1:], closeCh); end != -1 {
			parts = append(parts, lower[i:i+1+end+1])
			i += 1 + end
		}
	}

	// Also include unbracketed trailing metadata after resolution, " - <ep>", or title.
	tailStart := -1
	if c.parsed != nil && c.parsed.VideoResolution != "" {
		if idx := strings.Index(lower[scanStart:], strings.ToLower(c.parsed.VideoResolution)); idx != -1 {
			tailStart = scanStart + idx
		}
	}
	if tailStart == -1 {
		if idx := strings.Index(lower[scanStart:], " - "); idx != -1 {
			tailStart = scanStart + idx + 3
		}
	}
	if tailStart == -1 && c.parsed != nil && c.parsed.Title != "" {
		lowerTitle := strings.ToLower(strings.TrimSpace(c.parsed.Title))
		if lowerTitle != "" {
			if idx := strings.Index(lower[scanStart:], lowerTitle); idx != -1 {
				tailStart = scanStart + idx + len(lowerTitle)
			}
		}
	}
	if tailStart != -1 && tailStart < len(lower) {
		parts = append(parts, lower[tailStart:])
	}

	if len(parts) == 0 {
		return lower[scanStart:]
	}
	return strings.Join(parts, " ")
}

func hasLanguageTag(c *candidate, spec dubLanguageSpec) bool {
	metaLower := extractMetadataText(c)
	for _, tag := range spec.langTags {
		if len(tag) <= 2 {
			if containsEnclosedTerm(metaLower, tag) {
				return true
			}
			continue
		}
		if containsBoundedTerm(metaLower, tag) {
			return true
		}
	}
	return false
}

func hasSingleSubTag(c *candidate) bool {
	for _, s := range c.parsed.Subtitles {
		switch strings.ToLower(s) {
		case "sub", "subbed", "subtitled", "softsub", "softsubs", "hardsub", "hardsubs":
			return true
		}
	}
	return false
}

func hasOtherNonEnglishDubOrLanguage(c *candidate) bool {
	metaLower := extractMetadataText(c)
	for code, spec := range dubLanguageSpecs {
		if code == "en" {
			continue
		}
		if containsAnyBoundedTerm(metaLower, spec.explicitDubTerms) {
			return true
		}
		if spec.allowBareLangTag && hasLanguageTag(c, spec) && !containsAnyBoundedTerm(metaLower, spec.subOnlyTerms) && !hasSingleSubTag(c) {
			return true
		}
	}
	return false
}

func hasExplicitLanguageDub(c *candidate, spec dubLanguageSpec) bool {
	metaLower := extractMetadataText(c)
	if containsAnyBoundedTerm(metaLower, spec.explicitDubTerms) {
		return true
	}

	isSubOnly := containsAnyBoundedTerm(metaLower, spec.subOnlyTerms)
	hasLang := hasLanguageTag(c, spec)

	if hasLang && !isSubOnly {
		if hasDualAudioTag(c) || hasGenericDubTag(c) {
			return true
		}
		if spec.allowBareLangTag && !hasSingleSubTag(c) {
			return true
		}
	}

	return false
}

// matchDubLanguage checks whether a torrent candidate matches the requested dub/audio language.
// Returns (matched, exact), where exact is true for an explicit non-English language match
// (used to rank explicit dubs above generic Multi-Audio releases).
func matchDubLanguage(c *candidate, rawLang string) (matched bool, exact bool) {
	lang := normalizeDubLanguage(rawLang)
	if lang == "" {
		return true, false
	}

	if lang == "ja" {
		if hasMultipleAudio(c) || hasJapaneseAudioTag(c) {
			return true, false
		}
		// Reject single-language non-Japanese dub-only releases.
		if hasGenericDubTag(c) {
			return false, false
		}
		for code, spec := range dubLanguageSpecs {
			if code == "en" {
				if containsAnyBoundedTerm(c.lowerName, spec.explicitDubTerms) {
					return false, false
				}
				continue
			}
			if containsAnyBoundedTerm(c.lowerName, spec.explicitDubTerms) {
				return false, false
			}
		}
		return true, false
	}

	spec, known := dubLanguageSpecs[lang]
	if !known {
		if hasMultiAudioTag(c) {
			return true, false
		}
		if containsBoundedTerm(c.lowerName, lang+" dub") ||
			containsBoundedTerm(c.lowerName, lang+"-dub") ||
			containsBoundedTerm(c.lowerName, lang+" audio") ||
			(containsBoundedTerm(c.lowerName, lang) && (hasDualAudioTag(c) || hasGenericDubTag(c))) {
			return true, true
		}
		return false, false
	}

	if lang == "en" {
		if hasExplicitLanguageDub(c, spec) {
			return true, false
		}
		if hasMultiAudioTag(c) {
			return true, false
		}
		if hasDualAudioTag(c) {
			// Dual audio on anime trackers implies EN+JP unless explicitly tagged with another non-English language alone.
			if hasLanguageTag(c, spec) || !hasOtherNonEnglishDubOrLanguage(c) {
				return true, false
			}
			return false, false
		}
		if hasGenericDubTag(c) && !hasOtherNonEnglishDubOrLanguage(c) {
			return true, false
		}
		return false, false
	}

	if hasExplicitLanguageDub(c, spec) {
		return true, true
	}
	if hasMultiAudioTag(c) {
		return true, false
	}
	return false, false
}

func matchesIncludeTerms(lowerName string, includeTerms []string) bool {
	for _, clause := range includeTerms {
		clause = strings.TrimSpace(clause)
		if clause == "" {
			continue
		}
		alternatives := strings.Split(clause, ",")
		matchedClause := false
		hasNonEmptyAlt := false
		for _, alt := range alternatives {
			alt = strings.TrimSpace(alt)
			if alt == "" {
				continue
			}
			hasNonEmptyAlt = true
			if containsBoundedTerm(lowerName, alt) || (len(alt) > 3 && strings.Contains(lowerName, strings.ToLower(alt))) {
				matchedClause = true
				break
			}
		}
		if hasNonEmptyAlt && !matchedClause {
			return false
		}
	}
	return true
}
