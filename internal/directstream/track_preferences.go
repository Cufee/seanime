package directstream

import (
	"io"
	"path/filepath"
	"seanime/internal/database/db_bridge"
	"seanime/internal/matroska"
	"seanime/internal/mkvparser"
	"seanime/internal/player"
	"strings"
)

type playbackTrackState struct {
	playbackID string

	seenAudioTrack      bool
	lastAudioTrackID    int
	hasAppliedAudio     bool
	appliedAudioTrackID int

	seenSubtitleTrack      bool
	lastSubtitleTrackID    int
	hasAppliedSubtitle     bool
	appliedSubtitleTrackID int
}

func (m *Manager) wrapMKVReaderForMedia(s Stream, filename string, size int64, r io.ReadSeekCloser) io.ReadSeekCloser {
	if m == nil || m.db == nil || s == nil || s.Media() == nil || s.Media().ID <= 0 || size < 16 {
		return r
	}
	if !strings.EqualFold(filepath.Ext(filename), ".mkv") {
		return r
	}
	pref := db_bridge.ResolveMediaTrackPreference(m.db, s.Media().ID)
	if pref.IsEmpty() {
		return r
	}

	playbackID := ""
	if base := s.GetBaseStream(); base != nil && base.playbackInfo != nil {
		playbackID = base.playbackInfo.ID
	}
	cacheKey := playbackID + "|" + filename + "|" + pref.CacheKey()

	m.trackPatchMu.Lock()
	if m.trackPatchKey == cacheKey {
		prefix, ok := m.trackPatchPrefix, m.trackPatchOK
		m.trackPatchMu.Unlock()
		if ok && len(prefix) > 0 {
			return matroska.NewPatchedPrefixReadSeeker(r, size, prefix)
		}
		return r
	}
	m.trackPatchMu.Unlock()

	prefix, ok := matroska.PatchHeaderFromReader(r, size, pref)
	if ok && m.Logger != nil {
		m.Logger.Debug().
			Int("mediaId", s.Media().ID).
			Str("audioLanguage", pref.AudioLanguage).
			Str("subtitleLanguage", pref.SubtitleLanguage).
			Str("subtitleMode", string(pref.SubtitleMode)).
			Msg("directstream: Applied per-anime MKV default track flags")
	}

	m.trackPatchMu.Lock()
	m.trackPatchKey = cacheKey
	m.trackPatchPrefix = prefix
	m.trackPatchOK = ok
	m.trackPatchMu.Unlock()

	if ok && len(prefix) > 0 {
		return matroska.NewPatchedPrefixReadSeeker(r, size, prefix)
	}
	return r
}

func mkvMetadataToSelectionInfos(meta *mkvparser.Metadata) []matroska.TrackSelectionInfo {
	if meta == nil {
		return nil
	}
	out := make([]matroska.TrackSelectionInfo, 0, len(meta.AudioTracks)+len(meta.SubtitleTracks))
	for _, t := range meta.AudioTracks {
		if t == nil {
			continue
		}
		out = append(out, matroska.TrackSelectionInfo{
			Number:       int(t.Number),
			Type:         matroska.TypeAudio,
			Language:     t.Language,
			LanguageIETF: t.LanguageIETF,
			Name:         t.Name,
			Default:      t.Default,
			Forced:       t.Forced,
		})
	}
	for _, t := range meta.SubtitleTracks {
		if t == nil {
			continue
		}
		out = append(out, matroska.TrackSelectionInfo{
			Number:       int(t.Number),
			Type:         matroska.TypeSubtitle,
			Language:     t.Language,
			LanguageIETF: t.LanguageIETF,
			Name:         t.Name,
			Default:      t.Default,
			Forced:       t.Forced,
		})
	}
	return out
}

func toTrackInt(id interface{}) (int, bool) {
	switch v := id.(type) {
	case int:
		return v, true
	case int64:
		return int(v), true
	case float64:
		return int(v), true
	default:
		return 0, false
	}
}

func isBrowserHLSStream(cs Stream, info *player.PlaybackInfo) bool {
	if info != nil && info.DeliveryFormat == "hls" {
		return true
	}
	return cs != nil && cs.GetBaseStream() != nil && cs.GetBaseStream().browserPlayback
}

func (m *Manager) applyPreferredTracksOnLoad(cs Stream, info *player.PlaybackInfo) {
	if m == nil || m.db == nil || m.videoCore == nil || cs == nil || cs.Media() == nil || cs.Media().ID <= 0 || info == nil || info.MkvMetadata == nil {
		return
	}

	m.trackStateMu.Lock()
	alreadyApplied := m.trackState.playbackID == info.ID
	if !alreadyApplied {
		m.trackState = playbackTrackState{playbackID: info.ID}
	}
	m.trackStateMu.Unlock()
	if alreadyApplied {
		return
	}

	pref := db_bridge.ResolveMediaTrackPreference(m.db, cs.Media().ID)
	if pref.IsEmpty() {
		return
	}

	targetAudioNum, targetSubNum, disableSubs := matroska.SelectPreferredTrackNumbers(
		mkvMetadataToSelectionInfos(info.MkvMetadata),
		pref,
	)

	if targetAudioNum > 0 {
		targetAudioID := targetAudioNum
		if isBrowserHLSStream(cs, info) {
			foundHLS := false
			for idx, t := range info.MkvMetadata.AudioTracks {
				if t != nil && int(t.Number) == targetAudioNum {
					targetAudioID = idx
					foundHLS = true
					break
				}
			}
			if !foundHLS {
				targetAudioID = -1
			}
		}
		if targetAudioID >= 0 {
			m.trackStateMu.Lock()
			if m.trackState.playbackID == info.ID {
				m.trackState.hasAppliedAudio = true
				m.trackState.appliedAudioTrackID = targetAudioID
			}
			m.trackStateMu.Unlock()
			m.videoCore.SetAudioTrack(targetAudioID)
		}
	}

	if disableSubs {
		m.trackStateMu.Lock()
		if m.trackState.playbackID == info.ID {
			m.trackState.hasAppliedSubtitle = true
			m.trackState.appliedSubtitleTrackID = -1
		}
		m.trackStateMu.Unlock()
		m.videoCore.SetSubtitleTrack(-1)
	} else if targetSubNum > 0 {
		m.trackStateMu.Lock()
		if m.trackState.playbackID == info.ID {
			m.trackState.hasAppliedSubtitle = true
			m.trackState.appliedSubtitleTrackID = targetSubNum
		}
		m.trackStateMu.Unlock()
		m.videoCore.SetSubtitleTrack(targetSubNum)
	}
}

func (m *Manager) handleAudioTrackChanged(cs Stream, info *player.PlaybackInfo, trackID interface{}) {
	if m == nil || m.db == nil || cs == nil || cs.Media() == nil || cs.Media().ID <= 0 || info == nil || info.MkvMetadata == nil {
		return
	}
	trackNum, ok := toTrackInt(trackID)
	if !ok {
		return
	}

	m.trackStateMu.Lock()
	if m.trackState.playbackID != info.ID {
		m.trackState = playbackTrackState{playbackID: info.ID}
	}
	if m.trackState.hasAppliedAudio && trackNum == m.trackState.appliedAudioTrackID {
		m.trackState.hasAppliedAudio = false
		m.trackState.seenAudioTrack = true
		m.trackState.lastAudioTrackID = trackNum
		m.trackStateMu.Unlock()
		return
	}
	if !m.trackState.seenAudioTrack {
		m.trackState.seenAudioTrack = true
		m.trackState.lastAudioTrackID = trackNum
		m.trackStateMu.Unlock()
		return
	}
	if trackNum == m.trackState.lastAudioTrackID {
		m.trackStateMu.Unlock()
		return
	}
	m.trackState.lastAudioTrackID = trackNum
	m.trackState.hasAppliedAudio = false
	m.trackStateMu.Unlock()

	var matched *mkvparser.TrackInfo
	if isBrowserHLSStream(cs, info) {
		if trackNum >= 0 && trackNum < len(info.MkvMetadata.AudioTracks) {
			matched = info.MkvMetadata.AudioTracks[trackNum]
		}
	} else {
		for _, t := range info.MkvMetadata.AudioTracks {
			if t != nil && int(t.Number) == trackNum {
				matched = t
				break
			}
		}
	}
	if matched == nil {
		return
	}

	lang := matroska.NormalizeTrackLanguage(matched.LanguageIETF, matched.Language, matched.Name)
	if lang == "" {
		return
	}
	if err := db_bridge.UpdateMediaTrackAudioPreference(m.db, cs.Media().ID, lang); err != nil && m.Logger != nil {
		m.Logger.Warn().Err(err).Int("mediaId", cs.Media().ID).Msg("directstream: Failed to save remembered audio track preference")
	}
}

func (m *Manager) handleSubtitleTrackChanged(cs Stream, info *player.PlaybackInfo, trackID interface{}) {
	if m == nil || m.db == nil || cs == nil || cs.Media() == nil || cs.Media().ID <= 0 || info == nil || info.MkvMetadata == nil {
		return
	}
	trackNum, ok := toTrackInt(trackID)
	if !ok {
		return
	}

	m.trackStateMu.Lock()
	if m.trackState.playbackID != info.ID {
		m.trackState = playbackTrackState{playbackID: info.ID}
	}
	if m.trackState.hasAppliedSubtitle && trackNum == m.trackState.appliedSubtitleTrackID {
		m.trackState.hasAppliedSubtitle = false
		m.trackState.seenSubtitleTrack = true
		m.trackState.lastSubtitleTrackID = trackNum
		m.trackStateMu.Unlock()
		return
	}
	if !m.trackState.seenSubtitleTrack {
		m.trackState.seenSubtitleTrack = true
		m.trackState.lastSubtitleTrackID = trackNum
		m.trackStateMu.Unlock()
		return
	}
	if trackNum == m.trackState.lastSubtitleTrackID {
		m.trackStateMu.Unlock()
		return
	}
	m.trackState.lastSubtitleTrackID = trackNum
	m.trackState.hasAppliedSubtitle = false
	m.trackStateMu.Unlock()

	if trackNum < 0 {
		if err := db_bridge.UpdateMediaTrackSubtitlePreference(m.db, cs.Media().ID, "", matroska.SubtitleTrackModeOff); err != nil && m.Logger != nil {
			m.Logger.Warn().Err(err).Int("mediaId", cs.Media().ID).Msg("directstream: Failed to save remembered subtitle off preference")
		}
		return
	}

	var matched *mkvparser.TrackInfo
	for _, t := range info.MkvMetadata.SubtitleTracks {
		if t != nil && int(t.Number) == trackNum {
			matched = t
			break
		}
	}
	if matched == nil {
		return
	}

	lang := matroska.NormalizeTrackLanguage(matched.LanguageIETF, matched.Language, matched.Name)
	mode := matroska.ClassifySubtitleTrack(matched.Name, matched.Forced)
	if err := db_bridge.UpdateMediaTrackSubtitlePreference(m.db, cs.Media().ID, lang, mode); err != nil && m.Logger != nil {
		m.Logger.Warn().Err(err).Int("mediaId", cs.Media().ID).Msg("directstream: Failed to save remembered subtitle track preference")
	}
}
