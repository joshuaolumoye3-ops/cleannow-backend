package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Payment records the payment attempt for a booking.
type Payment struct {
	ID                uuid.UUID  `gorm:"type:char(36);primaryKey" json:"id"`
	BookingID         uuid.UUID  `gorm:"type:char(36);not null;index" json:"booking_id"`
	ClientID          uuid.UUID  `gorm:"type:char(36);not null" json:"client_id"`
	PaymentMethodID   uuid.UUID  `gorm:"type:char(36);not null" json:"payment_method_id"`
	Amount            int64      `gorm:"not null" json:"amount"`
	Status            string     `gorm:"type:varchar(50);not null" json:"status"`
	Provider          string     `gorm:"type:varchar(100);not null" json:"provider"`
	ProviderReference *string    `gorm:"type:varchar(255)" json:"provider_reference,omitempty"`
	HeldForPayout     bool       `gorm:"default:false" json:"held_for_payout"`
	PayoutHoldReason  *string    `gorm:"type:text" json:"payout_hold_reason,omitempty"`
	PayoutID          *uuid.UUID `gorm:"type:char(36)" json:"payout_id,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

func (p *Payment) BeforeCreate(tx *gorm.DB) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	return nil
}
