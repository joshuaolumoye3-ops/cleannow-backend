package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// BookingStatusLog records every status transition for a booking.
type BookingStatusLog struct {
	ID         uuid.UUID `gorm:"type:char(36);primaryKey" json:"id"`
	BookingID  uuid.UUID `gorm:"type:char(36);not null;index" json:"booking_id"`
	FromStatus *string   `gorm:"type:varchar(50)" json:"from_status,omitempty"`
	ToStatus   string    `gorm:"type:varchar(50);not null" json:"to_status"`
	Reason     *string   `gorm:"type:text" json:"reason,omitempty"`
	Actor      string    `gorm:"type:varchar(50);not null" json:"actor"`
	CreatedAt  time.Time `json:"created_at"`
}

func (log *BookingStatusLog) BeforeCreate(tx *gorm.DB) error {
	if log.ID == uuid.Nil {
		log.ID = uuid.New()
	}
	return nil
}
