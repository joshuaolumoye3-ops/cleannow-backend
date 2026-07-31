package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// NotificationBroadcast records one admin broadcast action, distinct from individual Notification rows.
// The Notification table still stores one row per recipient, while this table stores the broadcast event
// itself for admin history and audit purposes.
type NotificationBroadcast struct {
	ID             uuid.UUID      `gorm:"type:char(36);primaryKey" json:"id"`
	Title          string         `gorm:"type:varchar(255);not null" json:"title"`
	Body           string         `gorm:"type:longtext;not null" json:"body"`
	Segment        string         `gorm:"type:varchar(50);not null;index" json:"segment"`
	SpecificUserID *uuid.UUID     `gorm:"type:char(36);index" json:"specific_user_id,omitempty"`
	RecipientCount int            `gorm:"not null;default:0" json:"recipient_count"`
	SentByAdminID  uuid.UUID      `gorm:"type:char(36);not null;index" json:"sent_by_admin_id"`
	SentAt         time.Time      `gorm:"not null;index" json:"sent_at"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
	DeletedAt      gorm.DeletedAt `gorm:"index" json:"-"`
}

func (n *NotificationBroadcast) BeforeCreate(tx *gorm.DB) error {
	if n.ID == uuid.Nil {
		n.ID = uuid.New()
	}
	return nil
}
