package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// CommissionRule stores commission rates applied to cleaners.
// cleaner_id=NULL represents the platform default rule.
// Active overrides are enforced at the application level because MySQL does not
// support partial unique indexes in the same way Postgres does.
type CommissionRule struct {
	ID        uuid.UUID  `gorm:"type:char(36);primaryKey" json:"id"`
	CleanerID *uuid.UUID `gorm:"type:char(36);index" json:"cleaner_id,omitempty"`
	Rate      float64    `gorm:"type:double;not null;default:0.20" json:"rate"`
	TierName  *string    `gorm:"type:varchar(100)" json:"tier_name,omitempty"`
	IsActive  bool       `gorm:"not null;default:true;index" json:"is_active"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

func (r *CommissionRule) BeforeCreate(tx *gorm.DB) error {
	if r.ID == uuid.Nil {
		r.ID = uuid.New()
	}
	return nil
}
