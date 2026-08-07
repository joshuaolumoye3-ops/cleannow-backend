package services

import (
	"errors"
	"strconv"
	"strings"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// CleanerTier represents the tier level for a cleaner
type CleanerTier string

const (
	TierStandard      CleanerTier = "standard"
	TierLoyalProvider CleanerTier = "loyal_provider"
	TierTopProvider   CleanerTier = "top_provider"
)

func normalizeCommissionCleanerID(cleanerID *string) (*uuid.UUID, error) {
	if cleanerID == nil {
		return nil, nil
	}
	if *cleanerID == "" {
		return nil, nil
	}
	uid, err := uuid.Parse(*cleanerID)
	if err != nil {
		return nil, err
	}
	return &uid, nil
}

// GetCleanerTier determines which tier a cleaner qualifies for based on their profile
func GetCleanerTier(cleanerID string, db *gorm.DB) (CleanerTier, error) {
	if db == nil {
		db = database.DB
	}

	uid, err := uuid.Parse(cleanerID)
	if err != nil {
		return TierStandard, err
	}

	var profile models.CleanerProfile
	if err := db.First(&profile, "cleaner_id = ?", uid).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return TierStandard, nil
		}
		return TierStandard, err
	}

	settings, err := GetPlatformSettings()
	if err != nil {
		return TierStandard, err
	}

	// Check for top provider tier first (most restrictive)
	if profile.TotalJobsCompleted >= settings.TopProviderMinJobs &&
		profile.AverageRating >= settings.TopProviderMinRating {
		return TierTopProvider, nil
	}

	// Check for loyal provider tier
	if profile.TotalJobsCompleted >= settings.LoyalProviderMinJobs {
		return TierLoyalProvider, nil
	}

	return TierStandard, nil
}

func parsePlatformPercent(value string) (float64, bool) {
	normalized := strings.TrimSpace(value)
	if normalized == "" {
		return 0, false
	}
	parsed, err := strconv.ParseFloat(normalized, 64)
	if err != nil {
		return 0, false
	}
	if parsed < 0 || parsed > 100 {
		return 0, false
	}
	return parsed, true
}

func resolveCommissionRateFromSettings(settings *models.PlatformSettings, tier CleanerTier) (float64, bool) {
	if settings == nil {
		return 0, false
	}

	if percent, ok := parsePlatformPercent(settings.FeeSplitPlatformPercent); ok {
		return percent / 100, true
	}

	switch tier {
	case TierTopProvider:
		if settings.TopProviderCommissionRate > 0 {
			return settings.TopProviderCommissionRate, true
		}
	case TierLoyalProvider:
		if settings.LoyalProviderCommissionRate > 0 {
			return settings.LoyalProviderCommissionRate, true
		}
	default:
		if settings.StandardCommissionRate > 0 {
			return settings.StandardCommissionRate, true
		}
	}

	return 0, false
}

// GetCommissionRateByTier returns the commission rate for a specific tier
func GetCommissionRateByTier(tier CleanerTier, db *gorm.DB) float64 {
	if db == nil {
		db = database.DB
	}

	settings, err := GetPlatformSettings()
	if err != nil {
		return 0.20 // fallback to default
	}

	if rate, ok := resolveCommissionRateFromSettings(settings, tier); ok {
		return rate
	}

	return 0.20
}

func GetActiveCommissionRule(cleanerID *string, db *gorm.DB) (*models.CommissionRule, error) {
	if db == nil {
		db = database.DB
	}

	uid, err := normalizeCommissionCleanerID(cleanerID)
	if err != nil {
		return nil, err
	}

	query := db.Model(&models.CommissionRule{}).Where("is_active = ?", true)
	if uid == nil {
		query = query.Where("cleaner_id IS NULL")
	} else {
		query = query.Where("cleaner_id = ?", *uid)
	}

	var rule models.CommissionRule
	if err := query.Order("created_at desc").First(&rule).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}

	return &rule, nil
}

func SetActiveCommissionRule(cleanerID *string, rate float64, tierName *string, db *gorm.DB) (*models.CommissionRule, error) {
	if db == nil {
		db = database.DB
	}

	uid, err := normalizeCommissionCleanerID(cleanerID)
	if err != nil {
		return nil, err
	}

	tx := db.Begin()
	if tx.Error != nil {
		return nil, tx.Error
	}

	query := tx.Model(&models.CommissionRule{}).Where("is_active = ?", true)
	if uid == nil {
		query = query.Where("cleaner_id IS NULL")
	} else {
		query = query.Where("cleaner_id = ?", *uid)
	}

	if err := query.Update("is_active", false).Error; err != nil {
		tx.Rollback()
		return nil, err
	}

	rule := &models.CommissionRule{
		CleanerID: uid,
		Rate:      rate,
		TierName:  tierName,
		IsActive:  true,
	}

	if err := tx.Create(rule).Error; err != nil {
		tx.Rollback()
		return nil, err
	}

	if err := tx.Commit().Error; err != nil {
		return nil, err
	}

	return rule, nil
}

func ListPlatformCommissionRules() (map[string]interface{}, error) {
	var rules []models.CommissionRule
	if err := database.DB.Where("cleaner_id IS NULL").Order("created_at desc").Find(&rules).Error; err != nil {
		return nil, err
	}

	settings, err := GetPlatformSettings()
	if err != nil {
		return nil, err
	}

	currentDefault := &models.CommissionRule{
		Rate:     settings.StandardCommissionRate,
		TierName: func() *string { name := "standard"; return &name }(),
		IsActive: true,
	}

	return map[string]interface{}{
		"current_default": currentDefault,
		"history":         rules,
	}, nil
}
