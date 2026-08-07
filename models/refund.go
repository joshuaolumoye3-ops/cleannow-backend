package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Refund records a refund attempt for a booking payment.
type Refund struct {
	ID                              uuid.UUID  `gorm:"type:char(36);primaryKey" json:"id"`
	BookingID                       uuid.UUID  `gorm:"type:char(36);not null;index" json:"booking_id"`
	PaymentID                       uuid.UUID  `gorm:"type:char(36);not null" json:"payment_id"`
	Amount                          int64      `gorm:"not null" json:"amount"`
	FeeDeducted                     int64      `gorm:"default:0" json:"fee_deducted"`
	Reason                          string     `gorm:"type:text;not null" json:"reason"`
	Status                          string     `gorm:"type:varchar(50);not null" json:"status"`
	RejectionReason                 *string    `gorm:"type:text" json:"rejection_reason,omitempty"`
	ClientAccountDetails            string     `gorm:"type:text" json:"client_account_details,omitempty"`
	ClientAccountDetailsSubmittedAt *time.Time `json:"client_account_details_submitted_at,omitempty"`
	CreatedAt                       time.Time  `json:"created_at"`
	UpdatedAt                       time.Time  `json:"updated_at"`
}

func (r *Refund) BeforeCreate(tx *gorm.DB) error {
	if r.ID == uuid.Nil {
		r.ID = uuid.New()
	}
	return nil
}
