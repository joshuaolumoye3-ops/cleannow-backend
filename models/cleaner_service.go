package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// CleanerService is a join table between cleaners and services.
// NOTE: keep column names and table name consistent with matching_service.go expectations.
type CleanerService struct {
	ID        uuid.UUID      `gorm:"type:char(36);primaryKey" json:"id"`
	CleanerID uuid.UUID      `gorm:"type:char(36);not null;index" json:"cleaner_id"`
	ServiceID uuid.UUID      `gorm:"type:char(36);not null;index" json:"service_id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

func (cs *CleanerService) BeforeCreate(tx *gorm.DB) error {
	if cs.ID == uuid.Nil {
		cs.ID = uuid.New()
	}
	return nil
}
