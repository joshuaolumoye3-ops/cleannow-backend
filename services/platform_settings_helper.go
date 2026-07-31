package services

import (
	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/models"
	"gorm.io/gorm"
)

// FetchOrCreatePlatformSettingsModel returns the raw *models.PlatformSettings row.
// This is a thin, explicitly-named wrapper around FetchOrCreatePlatformSettings so
// callers that need Cloudinary credentials (e.g. chat file uploads) have a clear,
// self-describing entry point distinct from the notification-defaults helper.
func FetchOrCreatePlatformSettingsModel(db *gorm.DB) (*models.PlatformSettings, error) {
	if db == nil {
		db = database.DB
	}
	return FetchOrCreatePlatformSettings(db)
}
