package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// CleanerProfile stores cleaner-specific metadata used by the matching engine.
// Note: a spatial index on (base_lat, base_lng) is suggested for MySQL to
// allow bounding-box prefilters before running expensive haversine calculations.
type CleanerProfile struct {
	ID     uuid.UUID `gorm:"type:char(36);primaryKey" json:"id"`
	UserID uuid.UUID `gorm:"type:char(36);not null;uniqueIndex" json:"user_id"`
	Bio    *string   `gorm:"type:text" json:"bio,omitempty"`
	// Fields added in Cleaner Onboarding module:
	// - ProfilePhotoURL stores a link/path to the uploaded profile photo.
	// - BaseAddressLine stores a human-readable summary of the cleaner's contact address.
	// - RejectionReason is populated by admin when a cleaner is rejected.
	ProfilePhotoURL    *string        `gorm:"type:varchar(512)" json:"profile_photo_url,omitempty"`
	BaseAddressLine    *string        `gorm:"type:varchar(512)" json:"base_address_line,omitempty"`
	RejectionReason    *string        `gorm:"type:text" json:"rejection_reason,omitempty"`
	AverageRating      float64        `gorm:"type:double;default:0" json:"average_rating"`
	TotalJobsCompleted int            `gorm:"default:0" json:"total_jobs_completed"`
	ResponseRate       float64        `gorm:"type:double;default:0" json:"response_rate"`
	WorkRadiusKM       float64        `gorm:"type:double;default:5" json:"work_radius_km"`
	BaseLat            float64        `gorm:"type:double;index:idx_base_lat_lng" json:"base_lat"`
	BaseLng            float64        `gorm:"type:double;index:idx_base_lat_lng" json:"base_lng"`
	Status             string         `gorm:"type:varchar(50);default:'pending_review'" json:"status"`
	IsActive           bool           `gorm:"default:false" json:"is_active"`
	CreatedAt          time.Time      `json:"created_at"`
	UpdatedAt          time.Time      `json:"updated_at"`
	DeletedAt          gorm.DeletedAt `gorm:"index" json:"-"`
}

func (cp *CleanerProfile) BeforeCreate(tx *gorm.DB) error {
	if cp.ID == uuid.Nil {
		cp.ID = uuid.New()
	}
	return nil
}
