package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// JobProgressItem stores per-task completion progress for a booking.
type JobProgressItem struct {
	ID            uuid.UUID      `gorm:"type:char(36);primaryKey" json:"id"`
	BookingID     uuid.UUID      `gorm:"type:char(36);not null;index:idx_booking_progress,priority:1" json:"booking_id"`
	CleanerID     uuid.UUID      `gorm:"type:char(36);not null;index" json:"cleaner_id"`
	ItemKey       string         `gorm:"type:varchar(255);not null;index:idx_booking_progress,priority:2" json:"item_key"`
	ItemType      string         `gorm:"type:varchar(50);not null" json:"item_type"`
	Label         string         `gorm:"type:varchar(255);not null" json:"label"`
	Completed     bool           `gorm:"not null;default:false" json:"completed"`
	Approved      bool           `gorm:"not null;default:false" json:"approved"`
	Note          *string        `gorm:"type:text" json:"note,omitempty"`
	Disputed      bool           `gorm:"not null;default:false" json:"disputed"`
	DisputeReason *string        `gorm:"type:text" json:"dispute_reason,omitempty"`
	DisputedAt    *time.Time     `json:"disputed_at,omitempty"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
	DeletedAt     gorm.DeletedAt `gorm:"index" json:"-"`
}

func (p *JobProgressItem) BeforeCreate(tx *gorm.DB) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	if p.CreatedAt.IsZero() {
		p.CreatedAt = time.Now()
	}
	if p.UpdatedAt.IsZero() {
		p.UpdatedAt = p.CreatedAt
	}
	return nil
}
