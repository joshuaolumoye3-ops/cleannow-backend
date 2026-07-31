package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// BookingExtra snapshots the selected extra price at booking time so future price changes
// in the service extras catalog do not alter historical booking totals.
type BookingExtra struct {
	ID             uuid.UUID      `gorm:"type:char(36);primaryKey" json:"id"`
	BookingID      uuid.UUID      `gorm:"type:char(36);not null;index" json:"booking_id"`
	ServiceExtraID uuid.UUID      `gorm:"type:char(36);not null;index" json:"service_extra_id"`
	Quantity       int            `gorm:"default:1;not null" json:"quantity"`
	PriceAtBooking int64          `gorm:"not null" json:"price_at_booking"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
	DeletedAt      gorm.DeletedAt `gorm:"index" json:"-"`
}

func (be *BookingExtra) BeforeCreate(tx *gorm.DB) error {
	if be.ID == uuid.Nil {
		be.ID = uuid.New()
	}
	return nil
}
