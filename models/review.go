package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Review represents a client review for a completed booking.
type Review struct {
	ID        uuid.UUID `gorm:"type:char(36);primaryKey" json:"id"`
	BookingID uuid.UUID `gorm:"type:char(36);not null;uniqueIndex" json:"booking_id"`
	ClientID  uuid.UUID `gorm:"type:char(36);not null" json:"client_id"`
	CleanerID uuid.UUID `gorm:"type:char(36);not null" json:"cleaner_id"`
	Rating    int       `gorm:"not null" json:"rating"`
	Comment   *string   `gorm:"type:text" json:"comment,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

func (r *Review) BeforeCreate(tx *gorm.DB) error {
	if r.ID == uuid.Nil {
		r.ID = uuid.New()
	}
	return nil
}
