package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ClientProfile tracks the onboarding details for a client user.
type ClientProfile struct {
	ID              uuid.UUID `gorm:"type:char(36);primaryKey" json:"id"`
	UserID          uuid.UUID `gorm:"type:char(36);not null;uniqueIndex" json:"user_id"`
	PropertyType    string    `gorm:"type:enum('apartment','house','office','other');default:'other'" json:"property_type"`
	ProfilePhotoURL *string   `gorm:"type:varchar(512)" json:"profile_photo_url,omitempty"`
	Bedrooms        int       `gorm:"default:0" json:"bedrooms"`
	Bathrooms       int       `gorm:"default:0" json:"bathrooms"`
	SizeSQM         *float64  `gorm:"type:float" json:"size_sqm"`
	Notes           *string   `gorm:"type:text" json:"notes"`
	OnboardingStep  int       `gorm:"default:0" json:"onboarding_step"`
	TotalSpent      int64     `gorm:"default:0;not null" json:"total_spent"`
	// StripeCustomerID links this client to their Stripe Customer object so a
	// saved card can be re-charged off-session on later bookings without the
	// client re-entering card details. Never exposed in JSON responses.
	StripeCustomerID *string `gorm:"type:varchar(255);index" json:"-"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func (p *ClientProfile) BeforeCreate(tx *gorm.DB) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	return nil
}
