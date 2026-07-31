package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// NotificationSettings controls delivery preferences for a user's notifications.
// Transactional notifications are still created in-app even if other channels are disabled.
// The choice to fully honor all toggles today is a product decision; some transactional events
// like payment failures may deserve a future override to ensure delivery.
type NotificationSettings struct {
	ID                uuid.UUID `gorm:"type:char(36);primaryKey" json:"id"`
	UserID            uuid.UUID `gorm:"type:char(36);not null;uniqueIndex" json:"user_id"`
	PushEnabled       bool      `gorm:"not null;default:true" json:"push_enabled"`
	EmailEnabled      bool      `gorm:"not null;default:true" json:"email_enabled"`
	SMSEnabled        bool      `gorm:"not null;default:true" json:"sms_enabled"`
	PromotionsEnabled bool      `gorm:"not null;default:true" json:"promotions_enabled"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

func (n *NotificationSettings) BeforeCreate(tx *gorm.DB) error {
	if n.ID == uuid.Nil {
		n.ID = uuid.New()
	}
	return nil
}
