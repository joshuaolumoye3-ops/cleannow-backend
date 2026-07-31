package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Booking represents a client's booking and its lifecycle status.
// Prices are stored in minor units (e.g. kobo) to avoid floating point rounding problems.
type Booking struct {
	ID                uuid.UUID      `gorm:"type:char(36);primaryKey" json:"id"`
	ClientID          uuid.UUID      `gorm:"type:char(36);not null;index:idx_client_status" json:"client_id"`
	ServiceID         uuid.UUID      `gorm:"type:char(36);not null" json:"service_id"`
	AddressID         uuid.UUID      `gorm:"type:char(36);not null" json:"address_id"`
	CleanerID         *uuid.UUID     `gorm:"type:char(36)" json:"cleaner_id,omitempty"`
	ArrivedAt         *time.Time     `json:"arrived_at,omitempty"`
	Status            string         `gorm:"type:varchar(50);not null;index:idx_client_status" json:"status"`
	ScheduledDate     time.Time      `gorm:"type:date;not null" json:"scheduled_date"`
	ScheduledTime     string         `gorm:"type:varchar(20);not null" json:"scheduled_time"`
	Frequency         string         `gorm:"type:varchar(20);not null" json:"frequency"`
	Notes             *string        `gorm:"type:text" json:"notes,omitempty"`
	BasePrice         int64          `gorm:"not null" json:"base_price"`
	ExtrasTotal       int64          `gorm:"not null" json:"extras_total"`
	PromoDiscount     int64          `gorm:"default:0" json:"promo_discount"`
	TotalPrice        int64          `gorm:"not null" json:"total_price"`
	PaymentID         *uuid.UUID     `gorm:"type:char(36)" json:"payment_id,omitempty"`
	RecurringSeriesID *uuid.UUID     `gorm:"type:char(36);index" json:"recurring_series_id,omitempty"`
	CreatedAt         time.Time      `json:"created_at"`
	UpdatedAt         time.Time      `json:"updated_at"`
	DeletedAt         gorm.DeletedAt `gorm:"index" json:"-"`

	BookingExtras []BookingExtra     `gorm:"foreignKey:BookingID" json:"-"`
	StatusLogs    []BookingStatusLog `gorm:"foreignKey:BookingID" json:"-"`
}

func (b *Booking) BeforeCreate(tx *gorm.DB) error {
	if b.ID == uuid.Nil {
		b.ID = uuid.New()
	}
	return nil
}
