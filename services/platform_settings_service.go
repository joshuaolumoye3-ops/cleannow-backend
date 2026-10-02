package services

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/models"
	"gorm.io/gorm"
)

type PlatformSettingsUpdateRequest struct {
	// General
	PlatformName *string `json:"platform_name"`
	SupportEmail *string `json:"support_email"`
	SupportPhone *string `json:"support_phone"`
	Region       *string `json:"region"`
	Timezone     *string `json:"timezone" binding:"omitempty"`
	Currency     *string `json:"currency"`
	// Booking
	ExpiryTimeMinutes   *int  `json:"expiry_time_minutes"`
	MaxAdvanceDays      *int  `json:"max_advance_days"`
	MinLeadTimeHours    *int  `json:"min_lead_time_hours"`
	AllowRecurring      *bool `json:"allow_recurring"`
	AllowSameDay        *bool `json:"allow_same_day"`
	ExpressJobSurcharge *bool `json:"express_job_surcharge"`
	// ExpressJobSurchargeAmount: currency string, e.g. "15.00". Flat fee
	// added to a booking's total when the client requests express service
	// AND ExpressJobSurcharge (above) is enabled.
	ExpressJobSurchargeAmount *string `json:"express_job_surcharge_amount" binding:"omitempty,numeric"`
	// Cancellation
	EarlyCancellationWindowHours *int    `json:"early_cancellation_window_hours"`
	EarlyCancellationFeeAmount   *string `json:"early_cancellation_fee_amount"`
	LateCancellationWindowHours  *int    `json:"late_cancellation_window_hours"`
	FreeCancellationWindowHours  *int    `json:"free_cancellation_window_hours"`
	LateCancellationFeeAmount    *string `json:"late_cancellation_fee_amount"`
	FeeSplitCleanerPercent       *string `json:"fee_split_cleaner_percent"`
	FeeSplitPlatformPercent      *string `json:"fee_split_platform_percent"`
	WaiveFirstCancellation       *bool   `json:"waive_first_cancellation"`
	// Payout
	PayoutSchedule            *string `json:"payout_schedule"`
	PayoutDelayHours          *int    `json:"payout_delay_hours"`
	MinPayoutThresholdAmount  *string `json:"min_payout_threshold_amount"`
	AutoPayoutEnabled         *bool   `json:"auto_payout_enabled"`
	RequireReviewLargePayouts *bool   `json:"require_review_large_payouts"`
	// Commission tier settings
	LoyalProviderMinJobs        *int     `json:"loyal_provider_min_jobs"`
	TopProviderMinJobs          *int     `json:"top_provider_min_jobs"`
	TopProviderMinRating        *float64 `json:"top_provider_min_rating"`
	AutoUpgradeCleaners         *bool    `json:"auto_upgrade_cleaners"`
	NotifyCleanerTierChange     *bool    `json:"notify_cleaner_tier_change"`
	StandardCommissionRate      *float64 `json:"standard_commission_rate"`
	LoyalProviderCommissionRate *float64 `json:"loyal_provider_commission_rate"`
	TopProviderCommissionRate   *float64 `json:"top_provider_commission_rate"`
	// Legacy fields
	CancellationFullRefundHours   *int     `json:"cancellation_full_refund_hours"`
	CancellationLateFeePercent    *float64 `json:"cancellation_late_fee_percent"`
	MatchingBatchSize             *int     `json:"matching_batch_size"`
	BookingNotificationTTLMinutes *int     `json:"booking_notification_ttl_minutes"`
	PayoutAggregationWindowDays   *int     `json:"payout_aggregation_window_days"`
	MinimumPayoutAmount           *int64   `json:"minimum_payout_amount"`
	DefaultPushEnabled            *bool    `json:"default_push_enabled"`
	DefaultEmailEnabled           *bool    `json:"default_email_enabled"`
	DefaultSMSEnabled             *bool    `json:"default_sms_enabled"`
	DefaultPromotionsEnabled      *bool    `json:"default_promotions_enabled"`
	StorageProvider               *string  `json:"storage_provider"`
	CloudinaryCloudName           *string  `json:"cloudinary_cloud_name"`
	CloudinaryApiKey              *string  `json:"cloudinary_api_key"`
	CloudinaryApiSecret           *string  `json:"cloudinary_api_secret"`
	CloudinaryUploadPreset        *string  `json:"cloudinary_upload_preset"`
}

func DefaultPlatformSettings() *models.PlatformSettings {
	return &models.PlatformSettings{
		PlatformName:                  "CleanNow",
		SupportEmail:                  "support@cleannow.de",
		SupportPhone:                  "+49 821 45095341",
		Region:                        "Augsburg, Germany",
		Timezone:                      "Europe/Berlin",
		Currency:                      "EUR",
		ExpiryTimeMinutes:             15,
		MaxAdvanceDays:                60,
		MinLeadTimeHours:              2,
		AllowRecurring:                true,
		AllowSameDay:                  true,
		ExpressJobSurcharge:           true,
		ExpressJobSurchargeAmount:     "15.00",
		EarlyCancellationWindowHours:  24,
		EarlyCancellationFeeAmount:    "0.00",
		LateCancellationWindowHours:   6,
		FreeCancellationWindowHours:   24,
		LateCancellationFeeAmount:     "20.00",
		FeeSplitCleanerPercent:        "75",
		FeeSplitPlatformPercent:       "25",
		WaiveFirstCancellation:        true,
		PayoutSchedule:                "Weekly (every Monday)",
		PayoutDelayHours:              24,
		MinPayoutThresholdAmount:      "10.00",
		AutoPayoutEnabled:             true,
		RequireReviewLargePayouts:     false,
		CancellationFullRefundHours:   24,
		CancellationLateFeePercent:    0.10,
		MatchingBatchSize:             5,
		BookingNotificationTTLMinutes: 10,
		PayoutAggregationWindowDays:   7,
		MinimumPayoutAmount:           0,
		LoyalProviderMinJobs:          50,
		TopProviderMinJobs:            100,
		TopProviderMinRating:          4.80,
		AutoUpgradeCleaners:           true,
		NotifyCleanerTierChange:       true,
		StandardCommissionRate:        0.20,
		LoyalProviderCommissionRate:   0.15,
		TopProviderCommissionRate:     0.10,
		DefaultPushEnabled:            true,
		DefaultEmailEnabled:           true,
		DefaultSMSEnabled:             true,
		DefaultPromotionsEnabled:      true,
		StorageProvider:               "local",
	}
}

func FetchOrCreatePlatformSettings(db *gorm.DB) (*models.PlatformSettings, error) {
	if db == nil {
		db = database.DB
	}

	var settings models.PlatformSettings
	err := db.First(&settings).Error
	if err == nil {
		return &settings, nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		defaults := DefaultPlatformSettings()
		if err := db.Create(defaults).Error; err != nil {
			return nil, err
		}
		return defaults, nil
	}
	return nil, err
}

func GetPlatformSettings() (*models.PlatformSettings, error) {
	return FetchOrCreatePlatformSettings(nil)
}

func UpdatePlatformSettings(req PlatformSettingsUpdateRequest) (*models.PlatformSettings, error) {
	if err := validateCancellationPolicySettings(req); err != nil {
		return nil, err
	}

	settings, err := FetchOrCreatePlatformSettings(nil)
	if err != nil {
		return nil, err
	}

	updates := map[string]interface{}{}
	// General settings
	if req.PlatformName != nil {
		updates["platform_name"] = *req.PlatformName
	}
	if req.SupportEmail != nil {
		updates["support_email"] = *req.SupportEmail
	}
	if req.SupportPhone != nil {
		updates["support_phone"] = *req.SupportPhone
	}
	if req.Region != nil {
		updates["region"] = *req.Region
	}
	if req.Timezone != nil {
		if _, err := time.LoadLocation(*req.Timezone); err != nil {
			return nil, fmt.Errorf("invalid timezone %q: %w", *req.Timezone, err)
		}
		updates["timezone"] = *req.Timezone
	}
	if req.Currency != nil {
		updates["currency"] = *req.Currency
	}
	// Booking settings
	if req.ExpiryTimeMinutes != nil {
		updates["expiry_time_minutes"] = *req.ExpiryTimeMinutes
	}
	if req.MaxAdvanceDays != nil {
		updates["max_advance_days"] = *req.MaxAdvanceDays
	}
	if req.MinLeadTimeHours != nil {
		updates["min_lead_time_hours"] = *req.MinLeadTimeHours
	}
	if req.AllowRecurring != nil {
		updates["allow_recurring"] = *req.AllowRecurring
	}
	if req.AllowSameDay != nil {
		updates["allow_same_day"] = *req.AllowSameDay
	}
	if req.ExpressJobSurcharge != nil {
		updates["express_job_surcharge"] = *req.ExpressJobSurcharge
	}
	if req.ExpressJobSurchargeAmount != nil {
		updates["express_job_surcharge_amount"] = *req.ExpressJobSurchargeAmount
	}
	// Cancellation settings
	if req.EarlyCancellationWindowHours != nil {
		updates["early_cancellation_window_hours"] = *req.EarlyCancellationWindowHours
	}
	if req.EarlyCancellationFeeAmount != nil {
		updates["early_cancellation_fee_amount"] = *req.EarlyCancellationFeeAmount
	}
	if req.LateCancellationWindowHours != nil {
		updates["late_cancellation_window_hours"] = *req.LateCancellationWindowHours
	}
	if req.FreeCancellationWindowHours != nil {
		updates["free_cancellation_window_hours"] = *req.FreeCancellationWindowHours
	}
	if req.LateCancellationFeeAmount != nil {
		updates["late_cancellation_fee_amount"] = *req.LateCancellationFeeAmount
	}
	if req.FeeSplitCleanerPercent != nil {
		updates["fee_split_cleaner_percent"] = *req.FeeSplitCleanerPercent
	}
	if req.FeeSplitPlatformPercent != nil {
		updates["fee_split_platform_percent"] = *req.FeeSplitPlatformPercent
	}
	if req.WaiveFirstCancellation != nil {
		updates["waive_first_cancellation"] = *req.WaiveFirstCancellation
	}
	// Payout settings
	if req.PayoutSchedule != nil {
		updates["payout_schedule"] = *req.PayoutSchedule
	}
	if req.PayoutDelayHours != nil {
		updates["payout_delay_hours"] = *req.PayoutDelayHours
	}
	if req.MinPayoutThresholdAmount != nil {
		updates["min_payout_threshold_amount"] = *req.MinPayoutThresholdAmount
	}
	if req.AutoPayoutEnabled != nil {
		updates["auto_payout_enabled"] = *req.AutoPayoutEnabled
	}
	if req.RequireReviewLargePayouts != nil {
		updates["require_review_large_payouts"] = *req.RequireReviewLargePayouts
	}
	if req.LoyalProviderMinJobs != nil {
		updates["loyal_provider_min_jobs"] = *req.LoyalProviderMinJobs
	}
	if req.TopProviderMinJobs != nil {
		updates["top_provider_min_jobs"] = *req.TopProviderMinJobs
	}
	if req.TopProviderMinRating != nil {
		updates["top_provider_min_rating"] = *req.TopProviderMinRating
	}
	if req.AutoUpgradeCleaners != nil {
		updates["auto_upgrade_cleaners"] = *req.AutoUpgradeCleaners
	}
	if req.NotifyCleanerTierChange != nil {
		updates["notify_cleaner_tier_change"] = *req.NotifyCleanerTierChange
	}
	if req.StandardCommissionRate != nil {
		updates["standard_commission_rate"] = *req.StandardCommissionRate
	}
	if req.LoyalProviderCommissionRate != nil {
		updates["loyal_provider_commission_rate"] = *req.LoyalProviderCommissionRate
	}
	if req.TopProviderCommissionRate != nil {
		updates["top_provider_commission_rate"] = *req.TopProviderCommissionRate
	}
	// Legacy fields
	if req.CancellationFullRefundHours != nil {
		updates["cancellation_full_refund_hours"] = *req.CancellationFullRefundHours
	}
	if req.CancellationLateFeePercent != nil {
		updates["cancellation_late_fee_percent"] = *req.CancellationLateFeePercent
	}
	if req.MatchingBatchSize != nil {
		updates["matching_batch_size"] = *req.MatchingBatchSize
	}
	if req.BookingNotificationTTLMinutes != nil {
		updates["booking_notification_ttl_minutes"] = *req.BookingNotificationTTLMinutes
	}
	if req.PayoutAggregationWindowDays != nil {
		updates["payout_aggregation_window_days"] = *req.PayoutAggregationWindowDays
	}
	if req.MinimumPayoutAmount != nil {
		updates["minimum_payout_amount"] = *req.MinimumPayoutAmount
	}
	if req.DefaultPushEnabled != nil {
		updates["default_push_enabled"] = *req.DefaultPushEnabled
	}
	if req.DefaultEmailEnabled != nil {
		updates["default_email_enabled"] = *req.DefaultEmailEnabled
	}
	if req.DefaultSMSEnabled != nil {
		updates["default_sms_enabled"] = *req.DefaultSMSEnabled
	}
	if req.DefaultPromotionsEnabled != nil {
		updates["default_promotions_enabled"] = *req.DefaultPromotionsEnabled
	}
	if req.StorageProvider != nil {
		updates["storage_provider"] = *req.StorageProvider
	}
	if req.CloudinaryCloudName != nil {
		updates["cloudinary_cloud_name"] = *req.CloudinaryCloudName
	}
	if req.CloudinaryApiKey != nil {
		updates["cloudinary_api_key"] = *req.CloudinaryApiKey
	}
	if req.CloudinaryApiSecret != nil {
		updates["cloudinary_api_secret"] = *req.CloudinaryApiSecret
	}
	if req.CloudinaryUploadPreset != nil {
		updates["cloudinary_upload_preset"] = *req.CloudinaryUploadPreset
	}

	if len(updates) > 0 {
		if err := database.DB.Model(settings).Updates(updates).Error; err != nil {
			return nil, err
		}
	}

	if err := database.DB.First(settings, "id = ?", settings.ID).Error; err != nil {
		return nil, err
	}
	return settings, nil
}

func validateCancellationPolicySettings(req PlatformSettingsUpdateRequest) error {
	const maxCancellationWindowHours = 24 * 365 * 10
	windows := []struct {
		name  string
		value *int
	}{
		{name: "early_cancellation_window_hours", value: req.EarlyCancellationWindowHours},
		{name: "late_cancellation_window_hours", value: req.LateCancellationWindowHours},
		{name: "free_cancellation_window_hours", value: req.FreeCancellationWindowHours},
	}
	for _, window := range windows {
		if window.value != nil && (*window.value < 0 || *window.value > maxCancellationWindowHours) {
			return fmt.Errorf("%s must be between 0 and %d hours", window.name, maxCancellationWindowHours)
		}
	}

	amounts := []struct {
		name  string
		value *string
	}{
		{name: "early_cancellation_fee_amount", value: req.EarlyCancellationFeeAmount},
		{name: "late_cancellation_fee_amount", value: req.LateCancellationFeeAmount},
	}
	for _, amount := range amounts {
		if amount.value == nil {
			continue
		}
		normalized := strings.TrimSpace(*amount.value)
		parsed, err := strconv.ParseFloat(normalized, 64)
		if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) || parsed < 0 || parsed > 1_000_000_000 {
			return fmt.Errorf("%s must be a non-negative numeric amount no greater than 1000000000", amount.name)
		}
	}
	return nil
}
