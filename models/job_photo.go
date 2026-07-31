package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// JobPhoto stores proof-of-completion photos uploaded by a cleaner.
// A booking may have multiple photos, but the service layer must cap uploads at
// 10 per booking to prevent abuse and excessive storage use.
type JobPhoto struct {
	ID               uuid.UUID      `gorm:"type:char(36);primaryKey" json:"id"`
	BookingID        uuid.UUID      `gorm:"type:char(36);not null;index" json:"booking_id"`
	CleanerID        uuid.UUID      `gorm:"type:char(36);not null;index" json:"cleaner_id"`
	FileURL          string         `gorm:"type:varchar(512);not null" json:"file_url"`
	OriginalFilename string         `gorm:"type:varchar(255);not null" json:"original_filename"`
	MediaType        string         `gorm:"type:varchar(50);default:'job'" json:"media_type"`
	Note             *string        `gorm:"type:text" json:"note,omitempty"`
	PublicID         string         `gorm:"type:varchar(255)" json:"public_id,omitempty"`
	StorageProvider  string         `gorm:"type:varchar(50);default:'local'" json:"storage_provider"`
	UploadedAt       time.Time      `json:"uploaded_at"`
	CreatedAt        time.Time      `json:"created_at"`
	UpdatedAt        time.Time      `json:"updated_at"`
	DeletedAt        gorm.DeletedAt `gorm:"index" json:"-"`
}

func (jp *JobPhoto) BeforeCreate(tx *gorm.DB) error {
	if jp.ID == uuid.Nil {
		jp.ID = uuid.New()
	}
	if jp.UploadedAt.IsZero() {
		jp.UploadedAt = time.Now()
	}
	return nil
}
