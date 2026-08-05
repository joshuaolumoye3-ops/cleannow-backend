package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// PaymentMethod stores a tokenized payment reference for a client user.
type PaymentMethod struct {
	ID            uuid.UUID      `gorm:"type:char(36);primaryKey" json:"id"`
	UserID        uuid.UUID      `gorm:"type:char(36);not null;index" json:"user_id"`
	Provider      string         `gorm:"type:varchar(50);not null" json:"provider"`
	ProviderToken string         `gorm:"type:varchar(255);not null" json:"-"`
	// Brand is the card network (e.g. "visa", "mastercard") as reported by
	// Stripe — display-only, safe to expose.
	Brand         *string        `gorm:"type:varchar(20)" json:"brand"`
	Last4         *string        `gorm:"type:varchar(10)" json:"last4"`
	IsDefault     bool           `gorm:"default:false" json:"is_default"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
	DeletedAt     gorm.DeletedAt `gorm:"index" json:"-"`
}

func (pm *PaymentMethod) BeforeCreate(tx *gorm.DB) error {
	if pm.ID == uuid.Nil {
		pm.ID = uuid.New()
	}
	return nil
}
