package db_bridge

import (
	"errors"
	"seanime/internal/database/db"
	"seanime/internal/database/models"
	"seanime/internal/matroska"
	"strings"

	"github.com/goccy/go-json"
	"gorm.io/gorm"
)

// GetMediaTrackPreference returns the remembered per-anime audio/subtitle track preference, if any.
func GetMediaTrackPreference(database *db.Database, mediaId int) (*matroska.TrackDefaultPreference, error) {
	if database == nil || mediaId <= 0 {
		return &matroska.TrackDefaultPreference{}, nil
	}

	var res models.MediaTrackPreference
	err := database.Gorm().Where("media_id = ?", mediaId).First(&res).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &matroska.TrackDefaultPreference{}, nil
		}
		return nil, err
	}

	var pref matroska.TrackDefaultPreference
	if err := json.Unmarshal(res.Value, &pref); err != nil {
		return nil, err
	}
	return &pref, nil
}

// SaveMediaTrackPreference persists a per-anime track preference; an empty preference deletes the row.
func SaveMediaTrackPreference(database *db.Database, mediaId int, pref *matroska.TrackDefaultPreference) error {
	if database == nil || mediaId <= 0 {
		return nil
	}
	if pref == nil || pref.IsEmpty() {
		return DeleteMediaTrackPreference(database, mediaId)
	}

	cleaned := matroska.TrackDefaultPreference{
		AudioLanguage:    strings.ToLower(strings.TrimSpace(pref.AudioLanguage)),
		SubtitleLanguage: strings.ToLower(strings.TrimSpace(pref.SubtitleLanguage)),
		SubtitleMode:     pref.SubtitleMode,
	}
	bytes, err := json.Marshal(&cleaned)
	if err != nil {
		return err
	}

	var existing models.MediaTrackPreference
	err = database.Gorm().Where("media_id = ?", mediaId).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return database.Gorm().Create(&models.MediaTrackPreference{
			MediaID: mediaId,
			Value:   bytes,
		}).Error
	} else if err != nil {
		return err
	}

	return database.Gorm().Model(&models.MediaTrackPreference{}).
		Where("id = ?", existing.ID).
		Update("value", bytes).Error
}

// UpdateMediaTrackAudioPreference updates only the remembered audio language for mediaId.
func UpdateMediaTrackAudioPreference(database *db.Database, mediaId int, audioLang string) error {
	if database == nil || mediaId <= 0 {
		return nil
	}
	audioLang = strings.ToLower(strings.TrimSpace(audioLang))
	if audioLang == "" {
		return nil
	}
	pref, err := GetMediaTrackPreference(database, mediaId)
	if err != nil {
		return err
	}
	pref.AudioLanguage = audioLang
	return SaveMediaTrackPreference(database, mediaId, pref)
}

// UpdateMediaTrackSubtitlePreference updates only the remembered subtitle language and mode for mediaId.
func UpdateMediaTrackSubtitlePreference(database *db.Database, mediaId int, subLang string, mode matroska.SubtitleTrackMode) error {
	if database == nil || mediaId <= 0 {
		return nil
	}
	subLang = strings.ToLower(strings.TrimSpace(subLang))
	if subLang == "" && mode == "" {
		return nil
	}
	pref, err := GetMediaTrackPreference(database, mediaId)
	if err != nil {
		return err
	}
	if mode == matroska.SubtitleTrackModeOff {
		pref.SubtitleLanguage = ""
		pref.SubtitleMode = matroska.SubtitleTrackModeOff
	} else {
		pref.SubtitleLanguage = subLang
		pref.SubtitleMode = mode
	}
	return SaveMediaTrackPreference(database, mediaId, pref)
}

// DeleteMediaTrackPreference removes any remembered track preference for mediaId.
func DeleteMediaTrackPreference(database *db.Database, mediaId int) error {
	if database == nil || mediaId <= 0 {
		return nil
	}
	return database.Gorm().Where("media_id = ?", mediaId).Delete(&models.MediaTrackPreference{}).Error
}

// ResolveMediaTrackPreference returns the effective track default preference for mediaId.
// Remembered per-anime track selections (e.g. from web playback) take precedence;
// otherwise the resolved AutoSelectProfile dub language (per-anime filter -> global profile) is used.
func ResolveMediaTrackPreference(database *db.Database, mediaId int) matroska.TrackDefaultPreference {
	if database == nil || mediaId <= 0 {
		return matroska.TrackDefaultPreference{}
	}

	var out matroska.TrackDefaultPreference
	if saved, err := GetMediaTrackPreference(database, mediaId); err == nil && saved != nil {
		out = *saved
	}

	if out.AudioLanguage == "" {
		if profile := ResolveAutoSelectProfile(database, mediaId, ""); profile != nil {
			if dub := strings.TrimSpace(profile.DubLanguage); dub != "" {
				out.AudioLanguage = strings.ToLower(dub)
			}
		}
	}

	return out
}
