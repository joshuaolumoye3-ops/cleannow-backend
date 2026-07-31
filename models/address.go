package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Address represents a user's saved address (reused for both onboarding and address management)
type Address struct {
	ID           uuid.UUID      `gorm:"type:char(36);primaryKey" json:"id"`
	UserID       uuid.UUID      `gorm:"type:char(36);not null;index" json:"user_id"`
	Label        string         `gorm:"type:varchar(50);not null" json:"label"` // e.g., "home", "office", "other"
	AddressLine1 string         `gorm:"type:varchar(255);not null" json:"address_line1"`
	AddressLine2 string         `gorm:"type:varchar(255)" json:"address_line2"`
	City         string         `gorm:"type:varchar(100);not null" json:"city"`
	State        string         `gorm:"type:varchar(100)" json:"state"`
	PostalCode   string         `gorm:"type:varchar(20)" json:"postal_code"`
	Country      string         `gorm:"type:varchar(2);not null;default:'NG'" json:"country"` // ISO 3166-1 alpha-2
	Lat          float64        `gorm:"type:decimal(10,8)" json:"lat"`
	Lng          float64        `gorm:"type:decimal(11,8)" json:"lng"`
	IsDefault    bool           `gorm:"default:false" json:"is_default"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `gorm:"index" json:"-"`
}

func (a *Address) BeforeCreate(tx *gorm.DB) error {
	if a.ID == uuid.Nil {
		a.ID = uuid.New()
	}
	return nil
}
