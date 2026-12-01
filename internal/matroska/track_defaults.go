package matroska

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"strings"
)

const (
	// IDTrackFlagDefault is the Matroska TrackEntry FlagDefault element ID (0x88).
	// Per Matroska/RFC 9559, FlagDefault defaults to 1 when omitted.
	IDTrackFlagDefault uint32 = 0x88
	// IDTrackFlagForced is the Matroska TrackEntry FlagForced element ID (0x55AA).
	IDTrackFlagForced uint32 = 0x55AA
	// IDVoid is the EBML Void padding element ID (0xEC).
	IDVoid uint32 = 0xEC

	defaultHeaderReadLimit = 64 * 1024
	maxHeaderReadLimit     = 512 * 1024
)

// SubtitleTrackMode describes which kind of subtitle track should be marked default.
type SubtitleTrackMode string

const (
	// SubtitleTrackModeAuto prefers Signs & Songs / Forced subtitles when a dub audio
	// track is selected, and otherwise leaves subtitle defaults untouched.
	SubtitleTrackModeAuto SubtitleTrackMode = ""
	// SubtitleTrackModeSigns prefers Signs & Songs / Forced subtitle tracks.
	SubtitleTrackModeSigns SubtitleTrackMode = "signs"
	// SubtitleTrackModeFull prefers regular full-dialogue subtitle tracks (avoiding Signs/CC).
	SubtitleTrackModeFull SubtitleTrackMode = "full"
	// SubtitleTrackModeCC prefers closed-caption / SDH subtitle tracks.
	SubtitleTrackModeCC SubtitleTrackMode = "cc"
	// SubtitleTrackModeOff clears FlagDefault on all subtitle tracks.
	SubtitleTrackModeOff SubtitleTrackMode = "off"
)

// TrackDefaultPreference specifies desired default audio and subtitle tracks for an anime.
type TrackDefaultPreference struct {
	AudioLanguage    string            `json:"audioLanguage,omitempty"`
	SubtitleLanguage string            `json:"subtitleLanguage,omitempty"`
	SubtitleMode     SubtitleTrackMode `json:"subtitleMode,omitempty"`
}

// IsEmpty reports whether no audio or subtitle preference is configured.
func (p TrackDefaultPreference) IsEmpty() bool {
	return strings.TrimSpace(p.AudioLanguage) == "" &&
		strings.TrimSpace(p.SubtitleLanguage) == "" &&
		p.SubtitleMode == ""
}

// CacheKey returns a stable key representing this preference.
func (p TrackDefaultPreference) CacheKey() string {
	return strings.ToLower(strings.TrimSpace(p.AudioLanguage)) + "|" +
		strings.ToLower(strings.TrimSpace(p.SubtitleLanguage)) + "|" +
		string(p.SubtitleMode)
}

// TrackSelectionInfo holds track metadata used to select preferred audio/subtitle tracks.
type TrackSelectionInfo struct {
	Number       int
	Type         uint8 // TypeVideo, TypeAudio, TypeSubtitle
	Language     string
	LanguageIETF string
	Name         string
	Default      bool
	Forced       bool
}

type languageProfile struct {
	canonical string
	codes     []string // ISO 639-1, ISO 639-2/B, ISO 639-2/T, BCP-47 prefixes
	regions   []string // optional BCP-47 region qualifiers (e.g. "419", "br")
	nameTerms []string // track name terms
}

var knownLanguages = []languageProfile{
	{
		canonical: "en",
		codes:     []string{"en", "eng"},
		nameTerms: []string{"english", "eng"},
	},
	{
		canonical: "ja",
		codes:     []string{"ja", "jp", "jpn"},
		nameTerms: []string{"japanese", "jpn", "nihongo"},
	},
	{
		canonical: "fr",
		codes:     []string{"fr", "fre", "fra"},
		nameTerms: []string{"french", "français", "francais", "vf", "vff", "vfq"},
	},
	{
		canonical: "es-419",
		codes:     []string{"es-419", "es-la", "es-mx"},
		regions:   []string{"419", "la", "mx", "ar", "co", "cl"},
		nameTerms: []string{"latino", "latin american", "spanish[lat]", "latam", "es-la", "es-419"},
	},
	{
		canonical: "es",
		codes:     []string{"es", "spa", "es-es"},
		nameTerms: []string{"spanish", "español", "espanol", "castellano", "castilian", "spanish[esp]"},
	},
	{
		canonical: "pt-br",
		codes:     []string{"pt-br", "pob"},
		regions:   []string{"br"},
		nameTerms: []string{"portuguese[br]", "brazilian", "pt-br", "dublado", "português", "portugues"},
	},
	{
		canonical: "pt",
		codes:     []string{"pt", "por"},
		nameTerms: []string{"portuguese", "português", "portugues"},
	},
	{
		canonical: "de",
		codes:     []string{"de", "ger", "deu"},
		nameTerms: []string{"german", "deutsch"},
	},
	{
		canonical: "it",
		codes:     []string{"it", "ita"},
		nameTerms: []string{"italian", "italiano"},
	},
	{
		canonical: "ko",
		codes:     []string{"ko", "kor"},
		nameTerms: []string{"korean", "한국어"},
	},
	{
		canonical: "zh",
		codes:     []string{"zh", "chi", "zho", "cmn", "yue"},
		nameTerms: []string{"chinese", "mandarin", "cantonese"},
	},
	{
		canonical: "ru",
		codes:     []string{"ru", "rus"},
		nameTerms: []string{"russian", "русский"},
	},
	{
		canonical: "ar",
		codes:     []string{"ar", "ara"},
		nameTerms: []string{"arabic"},
	},
}

func lookupLanguageProfile(code string) (languageProfile, bool) {
	norm := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(code, "_", "-")))
	if norm == "" {
		return languageProfile{}, false
	}
	for _, p := range knownLanguages {
		if p.canonical == norm {
			return p, true
		}
		for _, c := range p.codes {
			if c == norm {
				return p, true
			}
		}
	}
	// Check primary subtag (e.g. "en-US" -> "en")
	if idx := strings.IndexByte(norm, '-'); idx > 0 {
		base := norm[:idx]
		for _, p := range knownLanguages {
			if p.canonical == base {
				return p, true
			}
			for _, c := range p.codes {
				if c == base {
					return p, true
				}
			}
		}
	}
	return languageProfile{}, false
}

// IsJapaneseLanguage reports whether the given language code refers to Japanese.
func IsJapaneseLanguage(code string) bool {
	p, ok := lookupLanguageProfile(code)
	return ok && p.canonical == "ja"
}

// NormalizeTrackLanguage maps MKV track language tags/name to a canonical lowercase code.
func NormalizeTrackLanguage(langIETF, lang, name string) string {
	ietf := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(langIETF, "_", "-")))
	iso := strings.ToLower(strings.TrimSpace(lang))
	lowerName := strings.ToLower(strings.TrimSpace(name))

	// Check region-specific profiles first (e.g. es-419, pt-br)
	for _, p := range knownLanguages {
		if len(p.regions) == 0 {
			continue
		}
		if ietf != "" {
			for _, c := range p.codes {
				if ietf == c {
					return p.canonical
				}
			}
		}
		if lowerName != "" && containsAnyTerm(lowerName, p.nameTerms) {
			return p.canonical
		}
	}

	if ietf != "" && ietf != "und" {
		if p, ok := lookupLanguageProfile(ietf); ok {
			return p.canonical
		}
		return ietf
	}
	if iso != "" && iso != "und" {
		if p, ok := lookupLanguageProfile(iso); ok {
			return p.canonical
		}
		return iso
	}
	if lowerName != "" {
		for _, p := range knownLanguages {
			if containsAnyTerm(lowerName, p.nameTerms) {
				return p.canonical
			}
		}
	}
	return ""
}

func containsAnyTerm(text string, terms []string) bool {
	for _, term := range terms {
		if len(term) <= 3 {
			// Require token boundary for short terms like "vf", "eng", "jpn"
			if hasWordToken(text, term) {
				return true
			}
		} else if strings.Contains(text, term) {
			return true
		}
	}
	return false
}

func hasWordToken(text, token string) bool {
	if text == token {
		return true
	}
	start := 0
	for {
		idx := strings.Index(text[start:], token)
		if idx < 0 {
			return false
		}
		pos := start + idx
		end := pos + len(token)
		leftOK := pos == 0 || !isASCIILetterOrDigit(text[pos-1])
		rightOK := end == len(text) || !isASCIILetterOrDigit(text[end])
		if leftOK && rightOK {
			return true
		}
		start = pos + 1
	}
}

func isASCIILetterOrDigit(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

// MatchTrackLanguage returns a match quality score (> 0 when matched) for a track against prefCode.
func MatchTrackLanguage(prefCode, trackLang, trackLangIETF, trackName string) int {
	pref := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(prefCode, "_", "-")))
	if pref == "" {
		return 0
	}

	ietf := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(trackLangIETF, "_", "-")))
	iso := strings.ToLower(strings.TrimSpace(trackLang))
	lowerName := strings.ToLower(strings.TrimSpace(trackName))

	// Exact IETF or ISO code match
	if ietf != "" && ietf == pref {
		return 100
	}
	if iso != "" && iso == pref {
		return 95
	}

	profile, ok := lookupLanguageProfile(pref)
	if !ok {
		// Fallback prefix match for non-standard BCP-47 tags
		if ietf != "" && (strings.HasPrefix(ietf, pref+"-") || strings.HasPrefix(pref, ietf+"-")) {
			return 80
		}
		return 0
	}

	// Region-specific preference (e.g. es-419, pt-br): strongly prefer matching region/name,
	// allow generic base language (es/pt) at lower score unless explicitly another region (e.g. es-ES).
	if len(profile.regions) > 0 {
		for _, c := range profile.codes {
			if ietf == c || iso == c {
				return 100
			}
		}
		if lowerName != "" && containsAnyTerm(lowerName, profile.nameTerms) {
			return 90
		}
		baseLang := profile.canonical[:strings.IndexByte(profile.canonical, '-')]
		baseProfile, _ := lookupLanguageProfile(baseLang)
		matchesBase := false
		for _, c := range baseProfile.codes {
			if ietf == c || iso == c {
				matchesBase = true
				break
			}
		}
		if matchesBase {
			// Avoid matching explicit Spain Spanish (es-ES) when asking for es-419
			if ietf != "" && strings.Contains(ietf, "-") {
				region := ietf[strings.IndexByte(ietf, '-')+1:]
				matchedRegion := false
				for _, r := range profile.regions {
					if r == region {
						matchedRegion = true
						break
					}
				}
				if !matchedRegion {
					return 0
				}
				return 95
			}
			if strings.Contains(lowerName, "castellano") || strings.Contains(lowerName, "[esp]") || strings.Contains(lowerName, "spain") {
				return 0
			}
			return 60
		}
		return 0
	}

	// Standard language profile
	for _, c := range profile.codes {
		if ietf == c || strings.HasPrefix(ietf, c+"-") {
			return 95
		}
		if iso == c {
			return 90
		}
	}
	if lowerName != "" && containsAnyTerm(lowerName, profile.nameTerms) {
		return 75
	}
	return 0
}

// ClassifySubtitleTrack classifies a subtitle track as signs, cc, or full dialogue.
func ClassifySubtitleTrack(name string, forced bool) SubtitleTrackMode {
	lower := strings.ToLower(strings.TrimSpace(name))
	if isCCTitle(lower) {
		return SubtitleTrackModeCC
	}
	if forced || isSignsTitle(lower) {
		return SubtitleTrackModeSigns
	}
	return SubtitleTrackModeFull
}

func isSignsTitle(lower string) bool {
	if lower == "" {
		return false
	}
	for _, term := range []string{"signs", "songs", "s&s", "forced", "typeset", "sign ", " sign", "[sign]", "only sign"} {
		if strings.Contains(lower, term) {
			return true
		}
	}
	return false
}

func isCCTitle(lower string) bool {
	if lower == "" {
		return false
	}
	for _, term := range []string{"[cc]", "(cc)", "closed caption", "sdh", "hearing impaired", "dubtitle", "dubtitles"} {
		if strings.Contains(lower, term) {
			return true
		}
	}
	return hasWordToken(lower, "cc")
}

func isCommentaryOrAD(name string) bool {
	lower := strings.ToLower(name)
	for _, term := range []string{"commentary", "audio description", "descriptive", "directors", "director's"} {
		if strings.Contains(lower, term) {
			return true
		}
	}
	return false
}

// SelectPreferredTrackNumbers picks the target audio and subtitle track numbers (1-based MKV TrackNumber)
// from tracks according to pref. Returns 0 when no matching track is found or no change is requested.
func SelectPreferredTrackNumbers(tracks []TrackSelectionInfo, pref TrackDefaultPreference) (audioTrackNum int, subTrackNum int, disableSubs bool) {
	if pref.IsEmpty() {
		return 0, 0, false
	}

	audioLang := strings.TrimSpace(pref.AudioLanguage)
	if audioLang != "" {
		bestScore := 0
		for _, t := range tracks {
			if t.Type != TypeAudio {
				continue
			}
			score := MatchTrackLanguage(audioLang, t.Language, t.LanguageIETF, t.Name)
			if score <= 0 {
				continue
			}
			if isCommentaryOrAD(t.Name) {
				score -= 40
			}
			if score > bestScore {
				bestScore = score
				audioTrackNum = t.Number
			}
		}
	}

	subMode := pref.SubtitleMode
	subLang := strings.TrimSpace(pref.SubtitleLanguage)

	// When a non-Japanese dub audio track is requested and no explicit subtitle mode was saved,
	// automatically prefer a Signs & Songs / Forced track for that language.
	if subMode == SubtitleTrackModeAuto && audioTrackNum > 0 && audioLang != "" && !IsJapaneseLanguage(audioLang) {
		subMode = SubtitleTrackModeSigns
		if subLang == "" {
			subLang = audioLang
		}
	}

	if subMode == SubtitleTrackModeOff {
		return audioTrackNum, 0, true
	}

	if subMode != "" || subLang != "" {
		bestScore := 0
		for _, t := range tracks {
			if t.Type != TypeSubtitle {
				continue
			}
			langScore := 50
			if subLang != "" {
				langScore = MatchTrackLanguage(subLang, t.Language, t.LanguageIETF, t.Name)
				if langScore <= 0 {
					continue
				}
			}
			kind := ClassifySubtitleTrack(t.Name, t.Forced)
			if subMode != "" && kind != subMode {
				continue
			}
			score := langScore
			if subMode == SubtitleTrackModeSigns && t.Forced {
				score += 10
			}
			if subMode == SubtitleTrackModeFull && strings.Contains(strings.ToLower(t.Name), "dialogue") {
				score += 5
			}
			if score > bestScore {
				bestScore = score
				subTrackNum = t.Number
			}
		}
	}

	return audioTrackNum, subTrackNum, false
}

// --- EBML low-level header patching ---

type ebmlElem struct {
	id        uint32
	start     int // byte offset of ID
	dataStart int // byte offset of payload
	end       int // byte offset right after payload
	sizeLen   int // byte length of VINT size field
	unknown   bool
}

type parsedTrackEntry struct {
	elem           ebmlElem
	info           TrackSelectionInfo
	hasFlagDefault bool
	flagDefault    ebmlElem
}

func readEBMLID(buf []byte, pos int) (uint32, int, bool) {
	if pos >= len(buf) {
		return 0, 0, false
	}
	first := buf[pos]
	if first == 0 {
		return 0, 0, false
	}
	length := 1
	mask := byte(0x80)
	for length <= 4 && (first&mask) == 0 {
		mask >>= 1
		length++
	}
	if length > 4 || pos+length > len(buf) {
		return 0, 0, false
	}
	var id uint32
	for i := 0; i < length; i++ {
		id = (id << 8) | uint32(buf[pos+i])
	}
	return id, pos + length, true
}

func readEBMLSize(buf []byte, pos int) (uint64, int, bool, bool) {
	if pos >= len(buf) {
		return 0, 0, false, false
	}
	first := buf[pos]
	if first == 0 {
		return 0, 0, false, false
	}
	length := 1
	mask := byte(0x80)
	for length <= 8 && (first&mask) == 0 {
		mask >>= 1
		length++
	}
	if length > 8 || pos+length > len(buf) {
		return 0, 0, false, false
	}
	val := uint64(first & (mask - 1))
	for i := 1; i < length; i++ {
		val = (val << 8) | uint64(buf[pos+i])
	}
	allOnes := (uint64(1) << (7 * uint(length))) - 1
	return val, pos + length, val == allOnes, true
}

func readEBMLElem(buf []byte, pos int) (ebmlElem, bool) {
	id, p2, ok := readEBMLID(buf, pos)
	if !ok {
		return ebmlElem{}, false
	}
	size, p3, unknown, ok := readEBMLSize(buf, p2)
	if !ok {
		return ebmlElem{}, false
	}
	end := p3
	if !unknown {
		if size > uint64(len(buf)-p3) {
			// Element extends past buffer; still record end as clamped or exact when small.
			if uint64(p3)+size > uint64(int(^uint(0)>>1)) {
				end = len(buf)
			} else {
				end = p3 + int(size)
			}
		} else {
			end = p3 + int(size)
		}
	}
	return ebmlElem{
		id:        id,
		start:     pos,
		dataStart: p3,
		end:       end,
		sizeLen:   p3 - p2,
		unknown:   unknown,
	}, true
}

func encodeEBMLID(id uint32) []byte {
	switch {
	case id <= 0xFF:
		return []byte{byte(id)}
	case id <= 0xFFFF:
		return []byte{byte(id >> 8), byte(id)}
	case id <= 0xFFFFFF:
		return []byte{byte(id >> 16), byte(id >> 8), byte(id)}
	default:
		return []byte{byte(id >> 24), byte(id >> 16), byte(id >> 8), byte(id)}
	}
}

func minVINTSizeWidth(size uint64) int {
	for w := 1; w <= 8; w++ {
		maxVal := (uint64(1) << (7 * uint(w))) - 2
		if size <= maxVal {
			return w
		}
	}
	return 8
}

func encodeEBMLSizeWithWidth(size uint64, width int) ([]byte, bool) {
	if width < 1 || width > 8 {
		return nil, false
	}
	maxVal := (uint64(1) << (7 * uint(width))) - 2
	if size > maxVal {
		return nil, false
	}
	out := make([]byte, width)
	v := size
	for i := width - 1; i >= 0; i-- {
		out[i] = byte(v & 0xFF)
		v >>= 8
	}
	out[0] |= byte(1 << (8 - width))
	return out, true
}

func encodeVoidElement(totalLen int) ([]byte, bool) {
	if totalLen == 0 {
		return nil, true
	}
	if totalLen < 2 {
		return nil, false
	}
	for w := 1; w <= 8; w++ {
		payloadLen := totalLen - 1 - w
		if payloadLen < 0 {
			return nil, false
		}
		sizeBytes, ok := encodeEBMLSizeWithWidth(uint64(payloadLen), w)
		if ok {
			out := make([]byte, totalLen)
			out[0] = byte(IDVoid)
			copy(out[1:], sizeBytes)
			return out, true
		}
	}
	return nil, false
}

func parseUintBE(b []byte) uint64 {
	var v uint64
	for _, x := range b {
		v = (v << 8) | uint64(x)
	}
	return v
}

// findTracksSpan scans an MKV header prefix and locates the Tracks element (and any
// immediately following Void element). Returns tracksFound, needMoreBytes, tracks, voidElem.
func findTracksSpan(buf []byte) (found bool, needEnd int, tracks ebmlElem, trailingVoid *ebmlElem) {
	if len(buf) < 16 {
		return false, 0, ebmlElem{}, nil
	}
	ebmlHdr, ok := readEBMLElem(buf, 0)
	if !ok || ebmlHdr.id != IDEBMLHeader || ebmlHdr.unknown || ebmlHdr.end > len(buf) {
		return false, 0, ebmlElem{}, nil
	}
	seg, ok := readEBMLElem(buf, ebmlHdr.end)
	if !ok || seg.id != IDSegment {
		return false, 0, ebmlElem{}, nil
	}

	pos := seg.dataStart
	for pos < len(buf) {
		elem, ok := readEBMLElem(buf, pos)
		if !ok || elem.unknown {
			return false, 0, ebmlElem{}, nil
		}
		if elem.id == IDTracks {
			if elem.end > len(buf) {
				return false, elem.end, ebmlElem{}, nil
			}
			// Peek at the immediately following element to see if it is a Void padding block.
			if elem.end+2 <= len(buf) {
				nextElem, nextOK := readEBMLElem(buf, elem.end)
				if nextOK && nextElem.id == IDVoid && !nextElem.unknown {
					if nextElem.end > len(buf) {
						return false, nextElem.end, ebmlElem{}, nil
					}
					trailingVoid = &nextElem
				}
			}
			return true, 0, elem, trailingVoid
		}
		if elem.id == IDCluster {
			return false, 0, ebmlElem{}, nil
		}
		if elem.end <= pos || elem.end > len(buf) {
			if elem.end > len(buf) && elem.end <= maxHeaderReadLimit {
				return false, elem.end, ebmlElem{}, nil
			}
			return false, 0, ebmlElem{}, nil
		}
		pos = elem.end
	}
	return false, 0, ebmlElem{}, nil
}

func parseTrackEntries(buf []byte, tracks ebmlElem) ([]parsedTrackEntry, bool) {
	var entries []parsedTrackEntry
	pos := tracks.dataStart
	for pos < tracks.end {
		te, ok := readEBMLElem(buf, pos)
		if !ok || te.unknown || te.end > tracks.end || te.end <= pos {
			return nil, false
		}
		if te.id == IDTrackEntry {
			entry := parsedTrackEntry{
				elem: te,
				info: TrackSelectionInfo{
					Default: true, // Matroska default when FlagDefault is omitted
				},
			}
			childPos := te.dataStart
			for childPos < te.end {
				ch, chOK := readEBMLElem(buf, childPos)
				if !chOK || ch.unknown || ch.end > te.end || ch.end <= childPos {
					return nil, false
				}
				payload := buf[ch.dataStart:ch.end]
				switch ch.id {
				case IDTrackNum:
					entry.info.Number = int(parseUintBE(payload))
				case IDTrackType:
					entry.info.Type = uint8(parseUintBE(payload))
				case IDTrackFlagDefault:
					entry.hasFlagDefault = true
					entry.flagDefault = ch
					entry.info.Default = parseUintBE(payload) != 0
				case IDTrackFlagForced:
					entry.info.Forced = parseUintBE(payload) != 0
				case IDLanguage:
					entry.info.Language = strings.TrimRight(string(payload), "\x00")
				case IDLanguageIETF:
					entry.info.LanguageIETF = strings.TrimRight(string(payload), "\x00")
				case IDTrackName:
					entry.info.Name = strings.TrimRight(string(payload), "\x00")
				}
				childPos = ch.end
			}
			if entry.info.Language == "" && entry.info.LanguageIETF == "" && NormalizeTrackLanguage("", "", entry.info.Name) == "" {
				entry.info.Language = "eng"
			}
			entries = append(entries, entry)
		}
		pos = te.end
	}
	return entries, len(entries) > 0
}

// PatchTracksHeader rewrites FlagDefault entries inside the MKV Tracks header to match pref
// without changing the length of header or shifting any byte offsets after Tracks (+ optional Void).
// Returns (patchedCopy, true) if changes were applied, or (nil, false) if unchanged or unsupported.
func PatchTracksHeader(header []byte, pref TrackDefaultPreference) ([]byte, bool) {
	if pref.IsEmpty() {
		return nil, false
	}
	found, _, tracksElem, trailingVoid := findTracksSpan(header)
	if !found {
		return nil, false
	}
	entries, ok := parseTrackEntries(header, tracksElem)
	if !ok {
		return nil, false
	}

	infos := make([]TrackSelectionInfo, len(entries))
	for i, e := range entries {
		infos[i] = e.info
	}
	targetAudio, targetSub, disableSubs := SelectPreferredTrackNumbers(infos, pref)
	if targetAudio == 0 && targetSub == 0 && !disableSubs {
		return nil, false
	}

	// Determine desired FlagDefault for each track entry.
	desired := make(map[int]bool) // entry index -> desired FlagDefault
	anyChange := false
	needsResize := false

	for i, e := range entries {
		var want bool
		shouldSet := false
		switch e.info.Type {
		case TypeAudio:
			if targetAudio != 0 {
				want = e.info.Number == targetAudio
				shouldSet = true
			}
		case TypeSubtitle:
			if disableSubs {
				want = false
				shouldSet = true
			} else if targetSub != 0 {
				want = e.info.Number == targetSub
				shouldSet = true
			}
		}
		if !shouldSet {
			continue
		}
		if e.info.Default == want {
			continue
		}
		desired[i] = want
		anyChange = true
		if !e.hasFlagDefault || (e.flagDefault.end-e.flagDefault.dataStart) != 1 {
			needsResize = true
		}
	}

	if !anyChange {
		return nil, false
	}

	// Fast path: every modified track already has a 1-byte FlagDefault element -> flip in place.
	if !needsResize {
		out := make([]byte, len(header))
		copy(out, header)
		for idx, want := range desired {
			val := byte(0)
			if want {
				val = 1
			}
			out[entries[idx].flagDefault.dataStart] = val
		}
		return out, true
	}

	// Resize path: rebuild Tracks body and absorb byte delta into an immediately following Void.
	var newTracksBody bytes.Buffer
	pos := tracksElem.dataStart
	entryByStart := make(map[int]int, len(entries))
	for i, e := range entries {
		entryByStart[e.elem.start] = i
	}
	for pos < tracksElem.end {
		child, ok := readEBMLElem(header, pos)
		if !ok || child.unknown || child.end > tracksElem.end {
			return nil, false
		}
		idx, isEntry := entryByStart[child.start]
		want, modify := desired[idx]
		if !isEntry || !modify {
			newTracksBody.Write(header[child.start:child.end])
			pos = child.end
			continue
		}

		e := entries[idx]
		valByte := byte(0)
		if want {
			valByte = 1
		}
		flagBytes := []byte{byte(IDTrackFlagDefault), 0x81, valByte}

		var entryBody bytes.Buffer
		if e.hasFlagDefault {
			entryBody.Write(header[e.elem.dataStart:e.flagDefault.start])
			entryBody.Write(flagBytes)
			entryBody.Write(header[e.flagDefault.end:e.elem.end])
		} else {
			entryBody.Write(header[e.elem.dataStart:e.elem.end])
			entryBody.Write(flagBytes)
		}

		newBody := entryBody.Bytes()
		sizeW := max(e.elem.sizeLen, minVINTSizeWidth(uint64(len(newBody))))
		sizeEnc, ok := encodeEBMLSizeWithWidth(uint64(len(newBody)), sizeW)
		if !ok {
			return nil, false
		}
		newTracksBody.Write(encodeEBMLID(IDTrackEntry))
		newTracksBody.Write(sizeEnc)
		newTracksBody.Write(newBody)
		pos = child.end
	}

	tracksPayload := newTracksBody.Bytes()
	tracksIDBytes := encodeEBMLID(IDTracks)
	spanEnd := tracksElem.end
	if trailingVoid != nil {
		spanEnd = trailingVoid.end
	}
	availableSpan := spanEnd - tracksElem.start

	minTracksSizeW := minVINTSizeWidth(uint64(len(tracksPayload)))
	// Try preferred width first (preserving original width if sufficient), and allow wider VINT
	// if needed to avoid a 1-byte leftover Void (EBML Void requires 0 or >=2 bytes).
	for tracksSizeW := max(tracksElem.sizeLen, minTracksSizeW); tracksSizeW <= 8; tracksSizeW++ {
		tracksSizeEnc, ok := encodeEBMLSizeWithWidth(uint64(len(tracksPayload)), tracksSizeW)
		if !ok {
			continue
		}
		tracksTotal := len(tracksIDBytes) + len(tracksSizeEnc) + len(tracksPayload)
		rem := availableSpan - tracksTotal
		if rem < 0 {
			return nil, false
		}
		if rem == 1 {
			continue
		}
		voidBytes, ok := encodeVoidElement(rem)
		if !ok {
			continue
		}

		out := make([]byte, len(header))
		copy(out, header[:tracksElem.start])
		cursor := tracksElem.start
		cursor += copy(out[cursor:], tracksIDBytes)
		cursor += copy(out[cursor:], tracksSizeEnc)
		cursor += copy(out[cursor:], tracksPayload)
		cursor += copy(out[cursor:], voidBytes)
		copy(out[cursor:], header[spanEnd:])
		return out, true
	}

	return nil, false
}

// PatchHeaderFromReader reads the MKV header prefix from r (restoring r's position to 0)
// and returns a patched prefix byte slice if pref applies to any tracks.
func PatchHeaderFromReader(r io.ReadSeeker, size int64, pref TrackDefaultPreference) ([]byte, bool) {
	if r == nil || size < 16 || pref.IsEmpty() {
		return nil, false
	}
	origPos, err := r.Seek(0, io.SeekCurrent)
	if err != nil {
		origPos = 0
	}
	defer func() {
		_, _ = r.Seek(origPos, io.SeekStart)
	}()

	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return nil, false
	}

	readSize := int64(defaultHeaderReadLimit)
	if size < readSize {
		readSize = size
	}
	buf := make([]byte, readSize)
	n, err := io.ReadFull(r, buf)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, false
	}
	buf = buf[:n]

	found, needEnd, _, _ := findTracksSpan(buf)
	if !found && needEnd > len(buf) && needEnd <= maxHeaderReadLimit {
		target := int64(needEnd)
		if target > size {
			target = size
		}
		extra := make([]byte, int(target)-len(buf))
		n2, err2 := io.ReadFull(r, extra)
		if err2 != nil && !errors.Is(err2, io.EOF) && !errors.Is(err2, io.ErrUnexpectedEOF) {
			return nil, false
		}
		buf = append(buf, extra[:n2]...)
	}

	return PatchTracksHeader(buf, pref)
}

// PatchedPrefixReadSeeker overlays an in-memory patched byte prefix at offset 0 over an underlying ReadSeekCloser
// while preserving total stream length and arbitrary seeks.
type PatchedPrefixReadSeeker struct {
	base   io.ReadSeekCloser
	size   int64
	prefix []byte
	pos    int64
}

// NewPatchedPrefixReadSeeker wraps base so reads covering [0, len(prefix)) return patched bytes.
func NewPatchedPrefixReadSeeker(base io.ReadSeekCloser, size int64, prefix []byte) io.ReadSeekCloser {
	if len(prefix) == 0 {
		return base
	}
	return &PatchedPrefixReadSeeker{
		base:   base,
		size:   size,
		prefix: prefix,
	}
}

func (p *PatchedPrefixReadSeeker) Read(dst []byte) (int, error) {
	if len(dst) == 0 {
		return 0, nil
	}
	if p.pos >= p.size {
		return 0, io.EOF
	}
	prefixLen := int64(len(p.prefix))
	if p.pos < prefixLen {
		n := copy(dst, p.prefix[p.pos:])
		p.pos += int64(n)
		return n, nil
	}
	if _, err := p.base.Seek(p.pos, io.SeekStart); err != nil {
		return 0, err
	}
	n, err := p.base.Read(dst)
	p.pos += int64(n)
	return n, err
}

func (p *PatchedPrefixReadSeeker) Seek(offset int64, whence int) (int64, error) {
	var target int64
	switch whence {
	case io.SeekStart:
		target = offset
	case io.SeekCurrent:
		target = p.pos + offset
	case io.SeekEnd:
		target = p.size + offset
	default:
		return 0, errors.New("matroska: invalid seek whence")
	}
	if target < 0 {
		return 0, errors.New("matroska: negative seek position")
	}
	p.pos = target
	return p.pos, nil
}

func (p *PatchedPrefixReadSeeker) Close() error {
	return p.base.Close()
}

// Helper for tests / callers checking big-endian uint encoding.
var _ = binary.BigEndian
