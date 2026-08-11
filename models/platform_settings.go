package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type PlatformSettings struct {
	ID uuid.UUID `gorm:"type:char(36);primaryKey" json:"id"`
	// General settings
	PlatformName string `gorm:"type:varchar(255);default:'CleanNow'" json:"platform_name"`
	SupportEmail string `gorm:"type:varchar(255)" json:"support_email"`
	SupportPhone string `gorm:"type:varchar(20)" json:"support_phone"`
	Region       string `gorm:"type:varchar(255)" json:"region"`
	// Timezone: IANA timezone name (e.g. "Europe/Berlin", "Africa/Lagos",
	// "America/New_York") that every scheduling decision — same-day
	// cutoffs, min_lead_time_hours, max_advance_days, the payout
	// scheduler's Friday/Saturday window — is evaluated against. Change
	// this to redeploy the same codebase correctly for a different
	// country/region, no code change needed.
	Timezone     string `gorm:"type:varchar(64);not null;default:'Europe/Berlin'" json:"timezone"`
	Currency     string `gorm:"type:varchar(3);default:'EUR'" json:"currency"`
	// Booking settings
	ExpiryTimeMinutes   int  `gorm:"not null;default:15" json:"expiry_time_minutes"`
	MaxAdvanceDays      int  `gorm:"not null;default:60" json:"max_advance_days"`
	MinLeadTimeHours    int  `gorm:"not null;default:2" json:"min_lead_time_hours"`
	AllowRecurring      bool `gorm:"not null;default:true" json:"allow_recurring"`
	AllowSameDay        bool `gorm:"not null;default:true" json:"allow_same_day"`
	ExpressJobSurcharge bool `gorm:"not null;default:true" json:"express_job_surcharge"`
	// ExpressJobSurchargeAmount is the flat fee (currency string, e.g.
	// "15.00") added to a booking's total when the client requests express
	// service on this order AND express_job_surcharge is enabled above.
	ExpressJobSurchargeAmount string `gorm:"type:varchar(20);default:'15.00'" json:"express_job_surcharge_amount"`
	// Cancellation settings
	EarlyCancellationWindowHours int    `gorm:"not null;default:24" json:"early_cancellation_window_hours"`
	EarlyCancellationFeeAmount   string `gorm:"type:varchar(20);default:'0.00'" json:"early_cancellation_fee_amount"`
	LateCancellationWindowHours  int    `gorm:"not null;default:6" json:"late_cancellation_window_hours"`
	FreeCancellationWindowHours  int    `gorm:"not null;default:24" json:"free_cancellation_window_hours"`
	LateCancellationFeeAmount    string `gorm:"type:varchar(20);default:'20.00'" json:"late_cancellation_fee_amount"`
	FeeSplitCleanerPercent       string `gorm:"type:varchar(10);default:'75'" json:"fee_split_cleaner_percent"`
	FeeSplitPlatformPercent      string `gorm:"type:varchar(10);default:'25'" json:"fee_split_platform_percent"`
	WaiveFirstCancellation       bool   `gorm:"not null;default:true" json:"waive_first_cancellation"`
	// Payout settings
	PayoutSchedule            string `gorm:"type:varchar(100);default:'Weekly'" json:"payout_schedule"`
	PayoutDelayHours          int    `gorm:"not null;default:24" json:"payout_delay_hours"`
	MinPayoutThresholdAmount  string `gorm:"type:varchar(20);default:'10.00'" json:"min_payout_threshold_amount"`
	AutoPayoutEnabled         bool   `gorm:"not null;default:true" json:"auto_payout_enabled"`
	RequireReviewLargePayouts bool   `gorm:"not null;default:false" json:"require_review_large_payouts"`
	// Commission tier settings
	LoyalProviderMinJobs        int     `gorm:"not null;default:50" json:"loyal_provider_min_jobs"`
	TopProviderMinJobs          int     `gorm:"not null;default:100" json:"top_provider_min_jobs"`
	TopProviderMinRating        float64 `gorm:"type:decimal(3,2);not null;default:4.80" json:"top_provider_min_rating"`
	AutoUpgradeCleaners         bool    `gorm:"not null;default:true" json:"auto_upgrade_cleaners"`
	NotifyCleanerTierChange     bool    `gorm:"not null;default:true" json:"notify_cleaner_tier_change"`
	StandardCommissionRate      float64 `gorm:"type:decimal(5,4);not null;default:0.20" json:"standard_commission_rate"`
	LoyalProviderCommissionRate float64 `gorm:"type:decimal(5,4);not null;default:0.15" json:"loyal_provider_commission_rate"`
	TopProviderCommissionRate   float64 `gorm:"type:decimal(5,4);not null;default:0.10" json:"top_provider_commission_rate"`
	// Legacy booking system fields
	CancellationFullRefundHours   int       `gorm:"not null;default:24" json:"cancellation_full_refund_hours"`
	CancellationLateFeePercent    float64   `gorm:"type:decimal(5,4);not null;default:0.10" json:"cancellation_late_fee_percent"`
	MatchingBatchSize             int       `gorm:"not null;default:5" json:"matching_batch_size"`
	BookingNotificationTTLMinutes int       `gorm:"not null;default:10" json:"booking_notification_ttl_minutes"`
	PayoutAggregationWindowDays   int       `gorm:"not null;default:7" json:"payout_aggregation_window_days"`
	MinimumPayoutAmount           int64     `gorm:"not null;default:0" json:"minimum_payout_amount"`
	DefaultPushEnabled            bool      `gorm:"not null;default:true" json:"default_push_enabled"`
	DefaultEmailEnabled           bool      `gorm:"not null;default:true" json:"default_email_enabled"`
	DefaultSMSEnabled             bool      `gorm:"not null;default:true" json:"default_sms_enabled"`
	DefaultPromotionsEnabled      bool      `gorm:"not null;default:true" json:"default_promotions_enabled"`
	StorageProvider               string    `gorm:"type:varchar(50);default:'local'" json:"storage_provider"`
	CloudinaryCloudName           string    `gorm:"type:varchar(255)" json:"cloudinary_cloud_name"`
	CloudinaryApiKey              string    `gorm:"type:varchar(255)" json:"cloudinary_api_key"`
	CloudinaryApiSecret           string    `gorm:"type:varchar(255)" json:"cloudinary_api_secret"`
	CloudinaryUploadPreset        string    `gorm:"type:varchar(255)" json:"cloudinary_upload_preset"`
	CreatedAt                     time.Time `json:"created_at"`
	UpdatedAt                     time.Time `json:"updated_at"`
}

func (p *PlatformSettings) BeforeCreate(tx *gorm.DB) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	return nil
}
