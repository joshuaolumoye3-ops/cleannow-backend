package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	RecurringSeriesStatusActive    = "active"
	RecurringSeriesStatusPaused    = "paused"
	RecurringSeriesStatusCancelled = "cancelled"
)

// RecurringSeries ties together a client, service, address, and recurrence rule.
// It is a series header for individual booking rows generated ahead by a fixed window.
// Generated bookings are real, fully independent bookings with their own payment and lifecycle.
type RecurringSeries struct {
	ID                 uuid.UUID `gorm:"type:char(36);primaryKey" json:"id"`
	ClientID           uuid.UUID `gorm:"type:char(36);not null;index:idx_recurring_client_status,priority:1" json:"client_id"`
	ServiceID          uuid.UUID `gorm:"type:char(36);not null" json:"service_id"`
	AddressID          uuid.UUID `gorm:"type:char(36);not null" json:"address_id"`
	Frequency          string    `gorm:"type:varchar(20);not null" json:"frequency"`
	DayOfWeek          int       `gorm:"not null" json:"day_of_week"`
	// SecondDayOfWeek, when set, makes this a "twice a week" series: an
	// occurrence lands on DayOfWeek AND SecondDayOfWeek every week,
	// regardless of Frequency (which is otherwise "weekly" in this mode —
	// biweekly/monthly don't combine with a second day).
	SecondDayOfWeek *int      `json:"second_day_of_week,omitempty"`
	PreferredTime      string    `gorm:"type:varchar(5);not null" json:"preferred_time"`
	ExtrasSnapshot     string    `gorm:"type:text;not null" json:"extras_snapshot"`
	Status             string    `gorm:"type:varchar(20);not null;default:'active';index:idx_recurring_client_status,priority:2" json:"status"`
	NextGenerationDate time.Time `gorm:"type:date;not null" json:"next_generation_date"`
	// AutoFundEnabled: when true, the platform charges the client's saved
	// card automatically ahead of each occurrence (see
	// services/recurring_autofund_scheduler.go) instead of requiring them
	// to manually open/pay for each one. Off by default — auto-charging is
	// opt-in, never assumed.
	AutoFundEnabled bool `gorm:"not null;default:false" json:"auto_fund_enabled"`
	// AutoFundLeadHours: how far ahead of the scheduled time to attempt the
	// automatic charge. Only two values are offered to the client: 24 (the
	// night before) or 2 (last-minute) — see dto.CreateBookingRequest.
	AutoFundLeadHours int `gorm:"not null;default:24" json:"auto_fund_lead_hours"`
	// PreferredCleanerID: once a cleaner completes an occurrence of this
	// series, they become the series' preferred cleaner — subsequent
	// occurrences assign directly to them (skipping the matching pool)
	// once funded, provided they're still active or completing.  Falls
	// back to normal matching automatically if they're ever unavailable.
	PreferredCleanerID *uuid.UUID `gorm:"type:char(36)" json:"preferred_cleaner_id,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`

	Bookings []Booking `gorm:"foreignKey:RecurringSeriesID" json:"-"`
}

func (r *RecurringSeries) BeforeCreate(tx *gorm.DB) error {
	if r.ID == uuid.Nil {
		r.ID = uuid.New()
	}
	return nil
}
