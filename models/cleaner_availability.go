package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// CleanerAvailability stores recurring availability windows for a cleaner.
type CleanerAvailability struct {
	ID        uuid.UUID      `gorm:"type:char(36);primaryKey" json:"id"`
	CleanerID uuid.UUID      `gorm:"type:char(36);not null;index" json:"cleaner_id"`
	DayOfWeek int            `gorm:"not null" json:"day_of_week"`                // 0=Sunday .. 6=Saturday
	StartTime string         `gorm:"type:varchar(5);not null" json:"start_time"` // "HH:MM"
	EndTime   string         `gorm:"type:varchar(5);not null" json:"end_time"`   // "HH:MM"
	IsActive  bool           `gorm:"default:true" json:"is_active"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

func (ca *CleanerAvailability) BeforeCreate(tx *gorm.DB) error {
	if ca.ID == uuid.Nil {
		ca.ID = uuid.New()
	}
	return nil
}
