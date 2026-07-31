package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Dispute represents a complaint tied to a booking.
// For MVP we enforce one active dispute per booking at a time via application logic
// and a unique booking_id constraint. Future versions may allow reopened disputes
// or dispute history rows instead.
type Dispute struct {
	ID                uuid.UUID  `gorm:"type:char(36);primaryKey" json:"id"`
	BookingID         uuid.UUID  `gorm:"type:char(36);not null;uniqueIndex" json:"booking_id"`
	RaisedByUserID    uuid.UUID  `gorm:"type:char(36);not null" json:"raised_by_user_id"`
	RaisedByRole      string     `gorm:"type:varchar(50);not null" json:"raised_by_role"`
	Reason            string     `gorm:"type:text;not null" json:"reason"`
	EvidenceURLs      string     `gorm:"type:text" json:"evidence_urls"`
	Status            string     `gorm:"type:varchar(50);not null;index:idx_dispute_status_created" json:"status"`
	ResolutionOutcome *string    `gorm:"type:varchar(50)" json:"resolution_outcome,omitempty"`
	RefundAmount      int64      `gorm:"default:0" json:"refund_amount"`
	PayoutAmount      int64      `gorm:"default:0" json:"payout_amount"`
	ResolutionNotes   *string    `gorm:"type:text" json:"resolution_notes,omitempty"`
	ResolvedByAdminID *uuid.UUID `gorm:"type:char(36)" json:"resolved_by_admin_id,omitempty"`
	ResolvedAt        *time.Time `json:"resolved_at,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

func (d *Dispute) BeforeCreate(tx *gorm.DB) error {
	if d.ID == uuid.Nil {
		d.ID = uuid.New()
	}
	return nil
}
