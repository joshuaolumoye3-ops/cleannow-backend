package admin

import (
	"net/http"

	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
)

type adminPlatformSettingsUpdateRequest struct {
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
	// ExpressJobSurchargeAmount: currency string, e.g. "15.00".
	ExpressJobSurchargeAmount *string `json:"express_job_surcharge_amount" binding:"omitempty,numeric"`
	// Cancellation
	EarlyCancellationWindowHours *int    `json:"early_cancellation_window_hours" binding:"omitempty,gte=0,lte=87600"`
	EarlyCancellationFeeAmount   *string `json:"early_cancellation_fee_amount" binding:"omitempty,numeric"`
	LateCancellationWindowHours  *int    `json:"late_cancellation_window_hours" binding:"omitempty,gte=0,lte=87600"`
	FreeCancellationWindowHours  *int    `json:"free_cancellation_window_hours" binding:"omitempty,gte=0,lte=87600"`
	LateCancellationFeeAmount    *string `json:"late_cancellation_fee_amount" binding:"omitempty,numeric"`
	FeeSplitCleanerPercent       *string `json:"fee_split_cleaner_percent"`
	FeeSplitPlatformPercent      *string `json:"fee_split_platform_percent"`
	WaiveFirstCancellation       *bool   `json:"waive_first_cancellation"`
	// Payout
	PayoutSchedule            *string `json:"payout_schedule"`
	PayoutDelayHours          *int    `json:"payout_delay_hours"`
	MinPayoutThresholdAmount  *string `json:"min_payout_threshold_amount"`
	AutoPayoutEnabled         *bool   `json:"auto_payout_enabled"`
	RequireReviewLargePayouts *bool   `json:"require_review_large_payouts"`
	// Legacy fields
	CancellationFullRefundHours   *int     `json:"cancellation_full_refund_hours" binding:"omitempty,min=0"`
	CancellationLateFeePercent    *float64 `json:"cancellation_late_fee_percent" binding:"omitempty,gt=0,lt=1"`
	MatchingBatchSize             *int     `json:"matching_batch_size" binding:"omitempty,min=1"`
	BookingNotificationTTLMinutes *int     `json:"booking_notification_ttl_minutes" binding:"omitempty,min=1"`
	PayoutAggregationWindowDays   *int     `json:"payout_aggregation_window_days" binding:"omitempty,min=1"`
	MinimumPayoutAmount           *int64   `json:"minimum_payout_amount" binding:"omitempty,min=0"`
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

func GetAdminPlatformSettings(c *gin.Context) {
	settings, err := services.GetPlatformSettings()
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "platform settings fetched", settings)
}

func UpdateAdminPlatformSettings(c *gin.Context) {
	var req adminPlatformSettingsUpdateRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	updateReq := services.PlatformSettingsUpdateRequest{
		// General
		PlatformName: req.PlatformName,
		SupportEmail: req.SupportEmail,
		SupportPhone: req.SupportPhone,
		Region:       req.Region,
		Timezone:     req.Timezone,
		Currency:     req.Currency,
		// Booking
		ExpiryTimeMinutes:         req.ExpiryTimeMinutes,
		MaxAdvanceDays:            req.MaxAdvanceDays,
		MinLeadTimeHours:          req.MinLeadTimeHours,
		AllowRecurring:            req.AllowRecurring,
		AllowSameDay:              req.AllowSameDay,
		ExpressJobSurcharge:       req.ExpressJobSurcharge,
		ExpressJobSurchargeAmount: req.ExpressJobSurchargeAmount,
		// Cancellation
		EarlyCancellationWindowHours: req.EarlyCancellationWindowHours,
		EarlyCancellationFeeAmount:   req.EarlyCancellationFeeAmount,
		LateCancellationWindowHours:  req.LateCancellationWindowHours,
		FreeCancellationWindowHours:  req.FreeCancellationWindowHours,
		LateCancellationFeeAmount:    req.LateCancellationFeeAmount,
		FeeSplitCleanerPercent:       req.FeeSplitCleanerPercent,
		FeeSplitPlatformPercent:      req.FeeSplitPlatformPercent,
		WaiveFirstCancellation:       req.WaiveFirstCancellation,
		// Payout
		PayoutSchedule:            req.PayoutSchedule,
		PayoutDelayHours:          req.PayoutDelayHours,
		MinPayoutThresholdAmount:  req.MinPayoutThresholdAmount,
		AutoPayoutEnabled:         req.AutoPayoutEnabled,
		RequireReviewLargePayouts: req.RequireReviewLargePayouts,
		// Legacy fields
		CancellationFullRefundHours:   req.CancellationFullRefundHours,
		CancellationLateFeePercent:    req.CancellationLateFeePercent,
		MatchingBatchSize:             req.MatchingBatchSize,
		BookingNotificationTTLMinutes: req.BookingNotificationTTLMinutes,
		PayoutAggregationWindowDays:   req.PayoutAggregationWindowDays,
		MinimumPayoutAmount:           req.MinimumPayoutAmount,
		DefaultPushEnabled:            req.DefaultPushEnabled,
		DefaultEmailEnabled:           req.DefaultEmailEnabled,
		DefaultSMSEnabled:             req.DefaultSMSEnabled,
		DefaultPromotionsEnabled:      req.DefaultPromotionsEnabled,
		StorageProvider:               req.StorageProvider,
		CloudinaryCloudName:           req.CloudinaryCloudName,
		CloudinaryApiKey:              req.CloudinaryApiKey,
		CloudinaryApiSecret:           req.CloudinaryApiSecret,
		CloudinaryUploadPreset:        req.CloudinaryUploadPreset,
	}

	settings, err := services.UpdatePlatformSettings(updateReq)
	if err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "platform settings updated", settings)
}
