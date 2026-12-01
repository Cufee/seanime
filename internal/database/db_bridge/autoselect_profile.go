package db_bridge

import (
	"errors"
	"seanime/internal/database/db"
	"seanime/internal/database/models"
	"seanime/internal/library/anime"
	"strings"

	"github.com/goccy/go-json"
	"gorm.io/gorm"
)

func FindAutoSelectProfile(db *db.Database) (*anime.AutoSelectProfile, bool) {
	profile, err := GetAutoSelectProfile(db)
	return profile, err == nil && profile.DbID != 0
}

// GetAutoSelectProfile returns the single autoselect profile if it exists
func GetAutoSelectProfile(db *db.Database) (*anime.AutoSelectProfile, error) {
	var res models.AutoSelectProfile
	err := db.Gorm().First(&res).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &anime.AutoSelectProfile{}, nil
		}
		return nil, err
	}

	// Unmarshal the data
	var profile anime.AutoSelectProfile
	if err := json.Unmarshal(res.Value, &profile); err != nil {
		return nil, err
	}
	profile.DbID = res.ID

	return &profile, nil
}

// SaveAutoSelectProfile saves or updates the autoselect profile
// Since there's only one profile at all time, this will create or update it
func SaveAutoSelectProfile(db *db.Database, profile *anime.AutoSelectProfile) error {
	// Marshal the data
	bytes, err := json.Marshal(profile)
	if err != nil {
		return err
	}

	// Check if a profile already exists
	var existing models.AutoSelectProfile
	err = db.Gorm().First(&existing).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		// Create new profile
		return db.Gorm().Create(&models.AutoSelectProfile{
			Value: bytes,
		}).Error
	} else if err != nil {
		return err
	}

	// Update existing profile
	return db.Gorm().Model(&models.AutoSelectProfile{}).
		Where("id = ?", existing.ID).
		Update("value", bytes).Error
}

// DeleteAutoSelectProfile deletes the autoselect profile
func DeleteAutoSelectProfile(db *db.Database) error {
	return db.Gorm().Where("1 = 1").Delete(&models.AutoSelectProfile{}).Error
}

func FindAutoSelectMediaFilter(db *db.Database, mediaId int) (*anime.AutoSelectMediaFilter, bool) {
	if db == nil || mediaId == 0 {
		return nil, false
	}
	filter, err := GetAutoSelectMediaFilter(db, mediaId)
	return filter, err == nil && filter.DbID != 0 && !filter.IsEmpty()
}

// GetAutoSelectMediaFilter returns the per-anime autoselect filter if it exists
func GetAutoSelectMediaFilter(db *db.Database, mediaId int) (*anime.AutoSelectMediaFilter, error) {
	if mediaId == 0 {
		return &anime.AutoSelectMediaFilter{}, nil
	}

	var res models.AutoSelectMediaFilter
	err := db.Gorm().Where("media_id = ?", mediaId).First(&res).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &anime.AutoSelectMediaFilter{MediaId: mediaId}, nil
		}
		return nil, err
	}

	var filter anime.AutoSelectMediaFilter
	if err := json.Unmarshal(res.Value, &filter); err != nil {
		return nil, err
	}
	filter.DbID = res.ID
	filter.MediaId = res.MediaID

	return &filter, nil
}

// SaveAutoSelectMediaFilter saves or updates the per-anime autoselect filter.
// If the filter has no active overrides, any existing record for that media is removed.
func SaveAutoSelectMediaFilter(db *db.Database, filter *anime.AutoSelectMediaFilter) error {
	if filter == nil || filter.MediaId == 0 {
		return errors.New("mediaId is required")
	}

	if filter.IsEmpty() {
		return DeleteAutoSelectMediaFilter(db, filter.MediaId)
	}

	prevDub := ""
	if prev, err := GetAutoSelectMediaFilter(db, filter.MediaId); err == nil && prev != nil {
		prevDub = strings.ToLower(strings.TrimSpace(prev.DubLanguage))
	}
	nextDub := strings.ToLower(strings.TrimSpace(filter.DubLanguage))

	bytes, err := json.Marshal(filter)
	if err != nil {
		return err
	}

	var existing models.AutoSelectMediaFilter
	err = db.Gorm().Where("media_id = ?", filter.MediaId).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		if err := db.Gorm().Create(&models.AutoSelectMediaFilter{
			MediaID: filter.MediaId,
			Value:   bytes,
		}).Error; err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else {
		if err := db.Gorm().Model(&models.AutoSelectMediaFilter{}).
			Where("id = ?", existing.ID).
			Update("value", bytes).Error; err != nil {
			return err
		}
	}

	// If the user explicitly changed DubLanguage, clear stale remembered audio/sub track overrides
	// so the new dub language filter takes effect immediately.
	if prevDub != nextDub {
		_ = DeleteMediaTrackPreference(db, filter.MediaId)
	}
	return nil
}

// DeleteAutoSelectMediaFilter deletes the per-anime autoselect filter
func DeleteAutoSelectMediaFilter(db *db.Database, mediaId int) error {
	if mediaId == 0 {
		return nil
	}
	if prev, err := GetAutoSelectMediaFilter(db, mediaId); err == nil && prev != nil && strings.TrimSpace(prev.DubLanguage) != "" {
		_ = DeleteMediaTrackPreference(db, mediaId)
	}
	return db.Gorm().Where("media_id = ?", mediaId).Delete(&models.AutoSelectMediaFilter{}).Error
}

// ResolveAutoSelectProfile loads the global auto-select profile (or a resolution fallback when none exists)
// and overlays any per-anime auto-select filter configured for mediaId.
func ResolveAutoSelectProfile(db *db.Database, mediaId int, fallbackResolution string) *anime.AutoSelectProfile {
	var base *anime.AutoSelectProfile
	if db != nil {
		if profile, found := FindAutoSelectProfile(db); found {
			base = profile
		}
	}
	if base == nil {
		base = &anime.AutoSelectProfile{
			MinSeeders: 0,
		}
		if fallbackResolution != "" {
			base.Resolutions = []string{fallbackResolution}
		}
	}

	if mediaId != 0 && db != nil {
		if mediaFilter, found := FindAutoSelectMediaFilter(db, mediaId); found {
			return base.MergeMediaFilter(mediaFilter)
		}
	}

	return base
}
