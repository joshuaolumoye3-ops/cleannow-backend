package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// BankDetail stores cleaner payout bank information.
// TODO: In production, account_number should be encrypted at rest (e.g., AES-256). Stored as plaintext here for development only.
type BankDetail struct {
	ID            uuid.UUID      `gorm:"type:char(36);primaryKey" json:"id"`
	CleanerID     uuid.UUID      `gorm:"type:char(36);not null;uniqueIndex" json:"cleaner_id"`
	BankName      string         `gorm:"type:varchar(255);not null" json:"bank_name"`
	AccountName   string         `gorm:"type:varchar(255);not null" json:"account_name"`
	AccountNumber string         `gorm:"type:varchar(64);not null" json:"account_number"` // store as string to preserve leading zeros
	BankCode      *string        `gorm:"type:varchar(64)" json:"bank_code,omitempty"`
	IsVerified    bool           `gorm:"default:false" json:"is_verified"`
	// Stripe Connect fields. StripeAccountID is set once the cleaner starts
	// onboarding (CreateStripeConnectedAccount); StripePayoutsEnabled only
	// flips true once Stripe itself confirms the account has finished KYC
	// and can actually receive transfers — always re-check this
	// server-side (GetStripeConnectedAccountStatus) rather than trusting a
	// cached true forever, since Stripe can also later disable an account.
	StripeAccountID     *string    `gorm:"type:varchar(255);index" json:"stripe_account_id,omitempty"`
	StripePayoutsEnabled bool      `gorm:"default:false" json:"stripe_payouts_enabled"`
	StripeOnboardedAt    *time.Time `json:"stripe_onboarded_at,omitempty"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
	DeletedAt     gorm.DeletedAt `gorm:"index" json:"-"`
}

func (bd *BankDetail) BeforeCreate(tx *gorm.DB) error {
	if bd.ID == uuid.Nil {
		bd.ID = uuid.New()
	}
	return nil
}
