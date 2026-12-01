package matroska

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type nopReadSeekCloser struct {
	*bytes.Reader
}

func (n nopReadSeekCloser) Close() error { return nil }

func buildTestEBMLElem(id uint32, body []byte) []byte {
	idBytes := encodeEBMLID(id)
	w := minVINTSizeWidth(uint64(len(body)))
	sizeBytes, ok := encodeEBMLSizeWithWidth(uint64(len(body)), w)
	if !ok {
		panic("failed to encode size")
	}
	var b bytes.Buffer
	b.Write(idBytes)
	b.Write(sizeBytes)
	b.Write(body)
	return b.Bytes()
}

type testTrackSpec struct {
	num         byte
	trackType   byte
	lang        string
	langIETF    string
	name        string
	flagDefault *byte // nil = omit FlagDefault (Matroska default = 1)
	flagForced  *byte
}

func buildTestTrackEntry(spec testTrackSpec) []byte {
	var body bytes.Buffer
	body.Write(buildTestEBMLElem(IDTrackNum, []byte{spec.num}))
	body.Write(buildTestEBMLElem(IDTrackType, []byte{spec.trackType}))
	if spec.flagDefault != nil {
		body.Write(buildTestEBMLElem(IDTrackFlagDefault, []byte{*spec.flagDefault}))
	}
	if spec.flagForced != nil {
		body.Write(buildTestEBMLElem(IDTrackFlagForced, []byte{*spec.flagForced}))
	}
	if spec.lang != "" {
		body.Write(buildTestEBMLElem(IDLanguage, []byte(spec.lang)))
	}
	if spec.langIETF != "" {
		body.Write(buildTestEBMLElem(IDLanguageIETF, []byte(spec.langIETF)))
	}
	if spec.name != "" {
		body.Write(buildTestEBMLElem(IDTrackName, []byte(spec.name)))
	}
	return buildTestEBMLElem(IDTrackEntry, body.Bytes())
}

func buildTestMKV(tracks []testTrackSpec, voidBytes int, clusterPayload []byte) ([]byte, int) {
	ebmlHdr := buildTestEBMLElem(IDEBMLHeader, buildTestEBMLElem(IDEBMLDocType, []byte("matroska")))

	var tracksBody bytes.Buffer
	for _, spec := range tracks {
		tracksBody.Write(buildTestTrackEntry(spec))
	}
	tracksElem := buildTestEBMLElem(IDTracks, tracksBody.Bytes())

	var voidElem []byte
	if voidBytes > 0 {
		var ok bool
		voidElem, ok = encodeVoidElement(voidBytes)
		if !ok {
			panic("invalid void size")
		}
	}

	clusterElem := buildTestEBMLElem(IDCluster, clusterPayload)

	var segBody bytes.Buffer
	segBody.Write(tracksElem)
	segBody.Write(voidElem)
	clusterRelOffset := segBody.Len()
	segBody.Write(clusterElem)

	segElem := buildTestEBMLElem(IDSegment, segBody.Bytes())
	segHdrLen := len(segElem) - segBody.Len()

	var full bytes.Buffer
	full.Write(ebmlHdr)
	full.Write(segElem)
	return full.Bytes(), len(ebmlHdr) + segHdrLen + clusterRelOffset
}

func bytePtr(v byte) *byte { return &v }

func parseDefaultsByTrackNum(t *testing.T, mkv []byte) map[int]bool {
	t.Helper()
	found, _, tracksElem, _ := findTracksSpan(mkv)
	if !found {
		t.Fatalf("failed to find Tracks element in MKV")
	}
	entries, ok := parseTrackEntries(mkv, tracksElem)
	if !ok {
		t.Fatalf("failed to parse TrackEntry elements")
	}
	out := make(map[int]bool, len(entries))
	for _, e := range entries {
		out[e.info.Number] = e.info.Default
	}
	return out
}

func TestPatchTracksHeader_InPlaceJudasLayout(t *testing.T) {
	// Mirrors real [Judas] dual-audio MKV: all audio/sub tracks have FlagDefault=0.
	clusterData := []byte("CLUSTER_PAYLOAD_BYTES_1234567890")
	mkv, clusterOffset := buildTestMKV([]testTrackSpec{
		{num: 1, trackType: TypeVideo, lang: "jpn", langIETF: "ja", name: "[Judas] x265 10b"},
		{num: 2, trackType: TypeAudio, lang: "jpn", langIETF: "ja", name: "Japanese", flagDefault: bytePtr(0)},
		{num: 3, trackType: TypeAudio, langIETF: "en", name: "English", flagDefault: bytePtr(0)},
		{num: 4, trackType: TypeSubtitle, langIETF: "en", name: "English", flagDefault: bytePtr(0)},
		{num: 5, trackType: TypeSubtitle, langIETF: "en", name: "English [CC]", flagDefault: bytePtr(0)},
		{num: 6, trackType: TypeSubtitle, langIETF: "en", name: "English [Signs]", flagDefault: bytePtr(0)},
	}, 0, clusterData)

	patched, ok := PatchTracksHeader(mkv, TrackDefaultPreference{AudioLanguage: "en"})
	if !ok {
		t.Fatalf("expected in-place patch to succeed")
	}
	if len(patched) != len(mkv) {
		t.Fatalf("length changed: got %d, want %d", len(patched), len(mkv))
	}
	if !bytes.Equal(patched[clusterOffset:], mkv[clusterOffset:]) {
		t.Fatalf("cluster bytes or offset changed")
	}

	defaults := parseDefaultsByTrackNum(t, patched)
	if defaults[2] {
		t.Errorf("expected Japanese audio (track 2) FlagDefault=false")
	}
	if !defaults[3] {
		t.Errorf("expected English audio (track 3) FlagDefault=true")
	}
	if defaults[4] || defaults[5] {
		t.Errorf("expected Full/CC English subs (tracks 4,5) FlagDefault=false, got 4=%v 5=%v", defaults[4], defaults[5])
	}
	if !defaults[6] {
		t.Errorf("expected English [Signs] (track 6) FlagDefault=true when dub audio is selected")
	}
}

func TestPatchTracksHeader_VoidAbsorbingInsert(t *testing.T) {
	// Track 2 (Japanese) omits FlagDefault (implicit 1); Track 3 (English) has FlagDefault=0.
	// Patching must insert FlagDefault=0 on Track 2 and shrink the trailing Void element.
	clusterData := []byte("CLUSTER_KEEP_EXACT_OFFSET")
	mkv, clusterOffset := buildTestMKV([]testTrackSpec{
		{num: 1, trackType: TypeVideo, lang: "jpn"},
		{num: 2, trackType: TypeAudio, lang: "jpn", name: "Japanese"}, // omitted FlagDefault -> implicit 1
		{num: 3, trackType: TypeAudio, lang: "eng", name: "English", flagDefault: bytePtr(0)},
		{num: 4, trackType: TypeSubtitle, lang: "eng", name: "English"},
		{num: 5, trackType: TypeSubtitle, lang: "eng", name: "Signs & Songs", flagDefault: bytePtr(0), flagForced: bytePtr(1)},
	}, 256, clusterData)

	patched, ok := PatchTracksHeader(mkv, TrackDefaultPreference{AudioLanguage: "en"})
	if !ok {
		t.Fatalf("expected void-absorbing patch to succeed")
	}
	if len(patched) != len(mkv) {
		t.Fatalf("length changed: got %d, want %d", len(patched), len(mkv))
	}
	if !bytes.Equal(patched[clusterOffset:], mkv[clusterOffset:]) {
		t.Fatalf("cluster offset or payload shifted!")
	}

	defaults := parseDefaultsByTrackNum(t, patched)
	if defaults[2] || !defaults[3] {
		t.Errorf("audio defaults wrong: track2=%v track3=%v", defaults[2], defaults[3])
	}
	if defaults[4] || !defaults[5] {
		t.Errorf("subtitle defaults wrong: track4=%v track5=%v", defaults[4], defaults[5])
	}
}

func TestPatchTracksHeader_VoidExactOneByteRemainderHandled(t *testing.T) {
	// Inserting FlagDefault=0 on Track 2 adds 3 bytes. With Void size = 4 bytes,
	// naive shrinking would leave 1 byte (invalid Void); widening Tracks VINT absorbs it.
	clusterData := []byte("CLUSTER_DATA")
	mkv, clusterOffset := buildTestMKV([]testTrackSpec{
		{num: 1, trackType: TypeAudio, lang: "jpn"},
		{num: 2, trackType: TypeAudio, lang: "eng", flagDefault: bytePtr(0)},
	}, 4, clusterData)

	patched, ok := PatchTracksHeader(mkv, TrackDefaultPreference{AudioLanguage: "en"})
	if !ok {
		t.Fatalf("expected patch to handle 1-byte void remainder via widened VINT")
	}
	if len(patched) != len(mkv) || !bytes.Equal(patched[clusterOffset:], mkv[clusterOffset:]) {
		t.Fatalf("offset or length changed")
	}
	defaults := parseDefaultsByTrackNum(t, patched)
	if defaults[1] || !defaults[2] {
		t.Errorf("unexpected defaults: %+v", defaults)
	}
}

func TestPatchTracksHeader_NoVoidFailsSafely(t *testing.T) {
	mkv, _ := buildTestMKV([]testTrackSpec{
		{num: 1, trackType: TypeAudio, lang: "jpn"}, // omits FlagDefault, needs +3 bytes
		{num: 2, trackType: TypeAudio, lang: "eng", flagDefault: bytePtr(0)},
	}, 0, []byte("CLUSTER"))

	patched, ok := PatchTracksHeader(mkv, TrackDefaultPreference{AudioLanguage: "en"})
	if ok || patched != nil {
		t.Fatalf("expected safe no-op when insertion needed without Void padding")
	}
}

func TestPatchTracksHeader_MissingRequestedLanguageUntouched(t *testing.T) {
	mkv, _ := buildTestMKV([]testTrackSpec{
		{num: 1, trackType: TypeAudio, lang: "jpn", flagDefault: bytePtr(1)},
		{num: 2, trackType: TypeAudio, lang: "eng", flagDefault: bytePtr(0)},
		{num: 3, trackType: TypeSubtitle, lang: "eng", name: "English", flagDefault: bytePtr(1)},
	}, 128, []byte("CLUSTER"))

	patched, ok := PatchTracksHeader(mkv, TrackDefaultPreference{AudioLanguage: "fr"})
	if ok || patched != nil {
		t.Fatalf("expected no patch when requested audio language is not present in file")
	}
}

func TestPatchTracksHeader_RememberedWebModesAndRegions(t *testing.T) {
	mkv, _ := buildTestMKV([]testTrackSpec{
		{num: 1, trackType: TypeAudio, lang: "jpn", name: "Japanese", flagDefault: bytePtr(0)},
		{num: 2, trackType: TypeAudio, lang: "spa", langIETF: "es-ES", name: "Spanish[ESP]", flagDefault: bytePtr(0)},
		{num: 3, trackType: TypeAudio, lang: "spa", langIETF: "es-419", name: "Spanish[LAT]", flagDefault: bytePtr(0)},
		{num: 4, trackType: TypeSubtitle, lang: "eng", name: "English", flagDefault: bytePtr(1)},
		{num: 5, trackType: TypeSubtitle, lang: "eng", name: "English [CC]", flagDefault: bytePtr(0)},
		{num: 6, trackType: TypeSubtitle, lang: "eng", name: "English [Signs]", flagDefault: bytePtr(0)},
	}, 128, []byte("CLUSTER"))

	// Spanish Latin America audio + CC English subs
	patched, ok := PatchTracksHeader(mkv, TrackDefaultPreference{
		AudioLanguage:    "es-419",
		SubtitleLanguage: "en",
		SubtitleMode:     SubtitleTrackModeCC,
	})
	if !ok {
		t.Fatalf("expected es-419 + cc patch to succeed")
	}
	defaults := parseDefaultsByTrackNum(t, patched)
	if !defaults[3] || defaults[2] || defaults[1] {
		t.Errorf("expected es-419 audio (track 3), got %+v", defaults)
	}
	if !defaults[5] || defaults[4] || defaults[6] {
		t.Errorf("expected English [CC] (track 5), got %+v", defaults)
	}

	// Subtitles Off + Japanese audio
	patchedOff, ok := PatchTracksHeader(mkv, TrackDefaultPreference{
		AudioLanguage: "ja",
		SubtitleMode:  SubtitleTrackModeOff,
	})
	if !ok {
		t.Fatalf("expected ja + off patch to succeed")
	}
	defaultsOff := parseDefaultsByTrackNum(t, patchedOff)
	if !defaultsOff[1] || defaultsOff[4] || defaultsOff[5] || defaultsOff[6] {
		t.Errorf("expected ja audio (1) and all subs off, got %+v", defaultsOff)
	}
}

func TestPatchedPrefixReadSeeker_RangeAndBoundary(t *testing.T) {
	clusterData := bytes.Repeat([]byte("ABCD"), 200)
	mkv, _ := buildTestMKV([]testTrackSpec{
		{num: 1, trackType: TypeAudio, lang: "jpn", flagDefault: bytePtr(0)},
		{num: 2, trackType: TypeAudio, lang: "eng", flagDefault: bytePtr(0)},
	}, 64, clusterData)

	pref := TrackDefaultPreference{AudioLanguage: "en"}
	patchedPrefix, ok := PatchHeaderFromReader(bytes.NewReader(mkv), int64(len(mkv)), pref)
	if !ok {
		t.Fatalf("expected PatchHeaderFromReader to patch MKV")
	}

	// Cut prefix slightly before end of file so reads cross the prefix->base boundary.
	partialPrefix := patchedPrefix[:len(mkv)-100]
	rs := NewPatchedPrefixReadSeeker(nopReadSeekCloser{bytes.NewReader(mkv)}, int64(len(mkv)), partialPrefix)
	defer rs.Close()

	// Full read
	got, err := io.ReadAll(rs)
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}
	if !bytes.Equal(got, patchedPrefix) {
		t.Fatalf("full read mismatch across prefix boundary")
	}

	// HTTP Range request crossing boundary
	req := httptest.NewRequest(http.MethodGet, "/stream.mkv", nil)
	req.Header.Set("Range", "bytes=10-150")
	rec := httptest.NewRecorder()
	http.ServeContent(rec, req, "stream.mkv", time.Time{}, rs)
	if rec.Code != http.StatusPartialContent {
		t.Fatalf("expected 206 Partial Content, got %d", rec.Code)
	}
	if !bytes.Equal(rec.Body.Bytes(), patchedPrefix[10:151]) {
		t.Fatalf("range response body mismatch")
	}
}
