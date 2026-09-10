package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ServiceExtra represents an optional add-on that belongs to a service.
// Price is stored in minor units (e.g. kobo) for safety and consistency.
type ServiceExtra struct {
	ID          uuid.UUID `gorm:"type:char(36);primaryKey" json:"id"`
	ServiceID   uuid.UUID `gorm:"type:char(36);not null;index" json:"service_id"`
	Name        string    `gorm:"type:varchar(150);not null" json:"name"`
	Description *string   `gorm:"type:text" json:"description,omitempty"`
	// German localized extra name
	DeutschExtraName *string        `gorm:"type:varchar(150)" json:"deutsch_extra_name,omitempty"`
	Price            int64          `gorm:"not null" json:"price"`
	IsActive         bool           `gorm:"default:true" json:"is_active"`
	DisplayOrder     int            `gorm:"default:0" json:"display_order"`
	CreatedAt        time.Time      `json:"created_at"`
	UpdatedAt        time.Time      `json:"updated_at"`
	DeletedAt        gorm.DeletedAt `gorm:"index" json:"-"`
}

func (e *ServiceExtra) BeforeCreate(tx *gorm.DB) error {
	if e.ID == uuid.Nil {
		e.ID = uuid.New()
	}
	return nil
}
