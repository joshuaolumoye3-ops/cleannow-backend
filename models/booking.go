package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Booking represents a client's booking and its lifecycle status.
// Prices are stored in minor units (e.g. kobo) to avoid floating point rounding problems.
type Booking struct {
	ID        uuid.UUID  `gorm:"type:char(36);primaryKey" json:"id"`
	ClientID  uuid.UUID  `gorm:"type:char(36);not null;index:idx_client_status" json:"client_id"`
	ServiceID uuid.UUID  `gorm:"type:char(36);not null" json:"service_id"`
	AddressID uuid.UUID  `gorm:"type:char(36);not null" json:"address_id"`
	CleanerID *uuid.UUID `gorm:"type:char(36);index" json:"cleaner_id,omitempty"`
	ArrivedAt *time.Time `json:"arrived_at,omitempty"`
	// EndedAt is set whenever the cleaner successfully submits all work for
	// the booking. It is deliberately updated again after a client dispute is
	// resolved and the cleaner resubmits the job.
	EndedAt       *time.Time `json:"ended_at,omitempty"`
	Status        string     `gorm:"type:varchar(50);not null;index:idx_client_status;index:idx_status_created_at,priority:1" json:"status"`
	ScheduledDate time.Time  `gorm:"type:date;not null;index" json:"scheduled_date"`
	ScheduledTime string     `gorm:"type:varchar(20);not null" json:"scheduled_time"`
	Frequency     string     `gorm:"type:varchar(20);not null" json:"frequency"`
	CustomDates   string     `gorm:"type:text" json:"custom_dates,omitempty"`
	Notes         *string    `gorm:"type:text" json:"notes,omitempty"`
	BasePrice     int64      `gorm:"not null" json:"base_price"`
	ExtrasTotal   int64      `gorm:"not null" json:"extras_total"`
	PromoDiscount int64      `gorm:"default:0" json:"promo_discount"`
	// ExpressSurcharge is the flat fee added when the client requested
	// express service and express_job_surcharge is enabled in platform
	// settings at the time of booking. Snapshotted here (not recomputed
	// from current settings later) so historical bookings keep the price
	// the client actually agreed to and paid, even if the admin later
	// changes the surcharge amount.
	ExpressSurcharge int64 `gorm:"default:0" json:"express_surcharge"`
	IsExpress        bool  `gorm:"default:false" json:"is_express"`
	TotalPrice       int64 `gorm:"not null" json:"total_price"`
	// Whether the cleaner will bring supplies/equipment for this booking.
	BringOwnSupplies bool `gorm:"default:true" json:"bring_own_supplies"`
	// Number of hours requested for this session (client-provided estimate).
	SessionHours int `gorm:"default:2" json:"session_hours"`
	// PlatformCommissionAmount / CleanerNetAmount are snapshotted once,
	// permanently, at the moment the client approves the completed job
	// (ApproveBookingCompletion, when payment is actually captured) — the
	// exact commission rate in effect for this cleaner at that instant,
	// locked in. This is what a cleaner's available_balance is computed
	// from. Deliberately NOT recomputed on the fly from the cleaner's
	// current commission rate: if the rate changes later (a tier upgrade,
	// an admin adjustment), that must never silently change what a
	// cleaner is owed for jobs already paid out for.
	PlatformCommissionAmount int64          `gorm:"default:0" json:"platform_commission_amount"`
	CleanerNetAmount         int64          `gorm:"default:0" json:"cleaner_net_amount"`
	PaymentID                *uuid.UUID     `gorm:"type:char(36)" json:"payment_id,omitempty"`
	RecurringSeriesID        *uuid.UUID     `gorm:"type:char(36);index" json:"recurring_series_id,omitempty"`
	AutoFundEnabled          bool           `gorm:"default:false" json:"auto_fund_enabled"`
	AutoFundLeadHours        int            `gorm:"default:24" json:"auto_fund_lead_hours"`
	CreatedAt                time.Time      `gorm:"index:idx_status_created_at,priority:2" json:"created_at"`
	UpdatedAt                time.Time      `json:"updated_at"`
	DeletedAt                gorm.DeletedAt `gorm:"index" json:"-"`

	BookingExtras []BookingExtra     `gorm:"foreignKey:BookingID" json:"-"`
	StatusLogs    []BookingStatusLog `gorm:"foreignKey:BookingID" json:"-"`
}

func (b *Booking) BeforeCreate(tx *gorm.DB) error {
	if b.ID == uuid.Nil {
		b.ID = uuid.New()
	}
	return nil
}
