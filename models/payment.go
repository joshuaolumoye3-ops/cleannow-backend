package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Payment records the payment attempt for a booking.
//
// Card data itself never touches this table (or any other part of this
// backend): only Stripe's own opaque identifiers are stored
// (checkout session id / payment intent id / payment method id) plus a
// last-4 digits string for display, on PaymentMethod. That keeps the
// service out of full PCI-DSS scope (SAQ A) since raw PAN/CVV only ever
// exists inside Stripe's hosted Checkout page or Stripe's own servers.
type Payment struct {
	ID                uuid.UUID  `gorm:"type:char(36);primaryKey" json:"id"`
	BookingID         uuid.UUID  `gorm:"type:char(36);not null;index" json:"booking_id"`
	ClientID          uuid.UUID  `gorm:"type:char(36);not null" json:"client_id"`
	// PaymentMethodID is nullable: when a booking is paid via a brand-new
	// Stripe Checkout session we don't know which card the client will use
	// until Stripe tells us via webhook, so the row is created without one
	// and it is filled in once the webhook confirms payment.
	PaymentMethodID *uuid.UUID `gorm:"type:char(36)" json:"payment_method_id,omitempty"`
	Amount          int64      `gorm:"not null" json:"amount"`
	Status          string     `gorm:"type:varchar(50);not null" json:"status"`
	Provider        string     `gorm:"type:varchar(100);not null" json:"provider"`
	// ProviderReference is used by non-Stripe providers (Flutterwave/Paystack).
	ProviderReference *string `gorm:"type:varchar(255)" json:"provider_reference,omitempty"`
	// Stripe-specific identifiers. Never expose these to the client — they're
	// only used server-side to reconcile webhooks and are excluded from JSON.
	StripeCheckoutSessionID *string    `gorm:"type:varchar(255);index" json:"-"`
	StripePaymentIntentID   *string    `gorm:"type:varchar(255);index" json:"-"`
	HeldForPayout           bool       `gorm:"default:false" json:"held_for_payout"`
	PayoutHoldReason        *string    `gorm:"type:text" json:"payout_hold_reason,omitempty"`
	PayoutID                *uuid.UUID `gorm:"type:char(36)" json:"payout_id,omitempty"`
	CreatedAt               time.Time  `json:"created_at"`
	UpdatedAt               time.Time  `json:"updated_at"`
}

func (p *Payment) BeforeCreate(tx *gorm.DB) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	return nil
}
