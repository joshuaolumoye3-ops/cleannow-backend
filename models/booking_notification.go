package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// BookingNotification tracks which cleaners were notified about a booking.
type BookingNotification struct {
	ID          uuid.UUID      `gorm:"type:char(36);primaryKey" json:"id"`
	BookingID   uuid.UUID      `gorm:"type:char(36);not null;index:idx_booking_status" json:"booking_id"`
	CleanerID   uuid.UUID      `gorm:"type:char(36);not null" json:"cleaner_id"`
	Status      string         `gorm:"type:varchar(50);not null;index:idx_booking_status" json:"status"` // sent/accepted/declined/expired/expired_superseded
	SentAt      time.Time      `json:"sent_at"`
	ExpiresAt   time.Time      `json:"expires_at"`
	RespondedAt *time.Time     `json:"responded_at,omitempty"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`
}

func (bn *BookingNotification) BeforeCreate(tx *gorm.DB) error {
	if bn.ID == uuid.Nil {
		bn.ID = uuid.New()
	}
	return nil
}
