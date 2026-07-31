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
	PreferredTime      string    `gorm:"type:varchar(5);not null" json:"preferred_time"`
	ExtrasSnapshot     string    `gorm:"type:text;not null" json:"extras_snapshot"`
	Status             string    `gorm:"type:varchar(20);not null;default:'active';index:idx_recurring_client_status,priority:2" json:"status"`
	NextGenerationDate time.Time `gorm:"type:date;not null" json:"next_generation_date"`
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
