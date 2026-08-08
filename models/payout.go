package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Payout records a batch transfer of cleaner earnings to the cleaner's bank account.
// bank_detail_snapshot stores a historical copy of the bank details at payout time.
// booking_ids is a JSON array of booking UUIDs included in this payout batch.
//
// Source distinguishes how the payout came to exist:
//   - "system": auto-aggregated by ReleasePaymentToPayout as captured payments
//     accumulate (booking_ids references the specific jobs it covers).
//   - "cleaner_request": the cleaner explicitly asked to withdraw a chosen
//     amount from their available balance (booking_ids is "[]" — it's a
//     direct wallet debit, not tied to specific jobs).
// Both flow through the exact same admin review/release pipeline below.
type Payout struct {
	ID                 uuid.UUID      `gorm:"type:char(36);primaryKey" json:"id"`
	CleanerID          uuid.UUID      `gorm:"type:char(36);not null;index:idx_payout_cleaner_status,priority:1;index:idx_payout_cleaner_created_at,priority:1" json:"cleaner_id"`
	Amount             int64          `gorm:"not null" json:"amount"`
	FeeDeducted        int64          `gorm:"default:0" json:"fee_deducted"`
	NetAmount          int64          `gorm:"not null" json:"net_amount"`
	Status             string         `gorm:"type:varchar(50);not null;index:idx_payout_cleaner_status,priority:2;index:idx_payout_status_created_at,priority:1" json:"status"`
	Source             string         `gorm:"type:varchar(20);not null;default:'system'" json:"source"`
	Provider           string         `gorm:"type:varchar(100);not null" json:"provider"`
	ProviderReference  *string        `gorm:"type:varchar(255)" json:"provider_reference,omitempty"`
	BankDetailSnapshot string         `gorm:"type:text;not null" json:"bank_detail_snapshot"`
	// StripeTransferID is set when this payout was actually paid via a real
	// Stripe Transfer (see processPayoutTransfer); nil means it went out
	// through the manual bank-transfer path (cleaner not yet connected to
	// Stripe) or hasn't been paid yet.
	StripeTransferID   *string        `gorm:"type:varchar(255);index" json:"stripe_transfer_id,omitempty"`
	BookingIDs         string         `gorm:"type:text;not null" json:"booking_ids"`
	PeriodStart        time.Time      `gorm:"type:date;not null" json:"period_start"`
	PeriodEnd          time.Time      `gorm:"type:date;not null" json:"period_end"`
	PaidAt             *time.Time     `json:"paid_at,omitempty"`
	HoldReason         *string        `gorm:"type:text" json:"hold_reason,omitempty"`
	// CreatedAt is also indexed standalone (not just the composite above)
	// since the payout scheduler cron scans "pending payouts older than N
	// hours" across all cleaners, not scoped to one cleaner.
	CreatedAt          time.Time      `gorm:"index:idx_payout_cleaner_created_at,priority:2;index:idx_payout_status_created_at,priority:2" json:"created_at"`
	UpdatedAt          time.Time      `json:"updated_at"`
	DeletedAt          gorm.DeletedAt `gorm:"index" json:"-"`
}

func (p *Payout) BeforeCreate(tx *gorm.DB) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	return nil
}
