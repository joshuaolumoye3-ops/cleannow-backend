package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Service represents a catalog cleaning service.
// NOTE: In a real payments system we'd use an integer minor-unit column like base_price_kobo
// to avoid floating point rounding issues. Here we use an integer price field in minor units
// so it is safe for money calculations and compatible with the rest of the app.
type Service struct {
	ID          uuid.UUID `gorm:"type:char(36);primaryKey" json:"id"`
	Name        string    `gorm:"type:varchar(150);uniqueIndex;not null" json:"name"`
	Description *string   `gorm:"type:text" json:"description,omitempty"`
	// German localized fields
	DeutschServiceName *string        `gorm:"type:varchar(150)" json:"deutsch_service_name,omitempty"`
	DeutschDescription *string        `gorm:"type:text" json:"deutsch_description,omitempty"`
	BasePrice          int64          `gorm:"not null" json:"base_price"`
	IconURL            *string        `gorm:"type:varchar(255)" json:"icon_url,omitempty"`
	Category           *string        `gorm:"type:varchar(100)" json:"category,omitempty"`
	IsActive           bool           `gorm:"default:true" json:"is_active"`
	DisplayOrder       int            `gorm:"default:0" json:"display_order"`
	Extras             []ServiceExtra `gorm:"foreignKey:ServiceID" json:"-"`
	CreatedAt          time.Time      `json:"created_at"`
	UpdatedAt          time.Time      `json:"updated_at"`
	DeletedAt          gorm.DeletedAt `gorm:"index" json:"-"`
}

func (s *Service) BeforeCreate(tx *gorm.DB) error {
	if s.ID == uuid.Nil {
		s.ID = uuid.New()
	}
	return nil
}
