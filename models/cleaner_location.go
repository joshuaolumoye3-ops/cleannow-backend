package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// CleanerLocation stores the most recent GPS position for an active cleaner.
// This is an upsert-only table because the app only needs the latest coordinates
// for live tracking; a history table is a future enhancement when replay
// or route analysis is required.
type CleanerLocation struct {
	ID        uuid.UUID      `gorm:"type:char(36);primaryKey" json:"id"`
	CleanerID uuid.UUID      `gorm:"type:char(36);not null;uniqueIndex" json:"cleaner_id"`
	Lat       float64        `gorm:"type:decimal(10,8);not null" json:"lat"`
	Lng       float64        `gorm:"type:decimal(11,8);not null" json:"lng"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

func (cl *CleanerLocation) BeforeCreate(tx *gorm.DB) error {
	if cl.ID == uuid.Nil {
		cl.ID = uuid.New()
	}
	return nil
}
