package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// CleanerDocument stores uploaded compliance documents for cleaners.
// A unique composite index on (cleaner_id, document_type) enforces one row per type per cleaner.
type CleanerDocument struct {
	ID               uuid.UUID `gorm:"type:char(36);primaryKey" json:"id"`
	CleanerID        uuid.UUID `gorm:"type:char(36);not null;uniqueIndex:idx_cleaner_doc" json:"cleaner_id"`
	DocumentType     string    `gorm:"type:varchar(50);not null;uniqueIndex:idx_cleaner_doc" json:"document_type"` // national_id/proof_of_address/insurance/background_check
	FileURL          string    `gorm:"type:varchar(512);not null" json:"file_url"`
	OriginalFilename string    `gorm:"type:varchar(255)" json:"original_filename"`
	FileSizeBytes    int64     `gorm:"not null" json:"file_size_bytes"`
	MIMEType         string    `gorm:"type:varchar(128)" json:"mime_type"`
	// StorageProvider is "cloudinary" or "local" — set by utils.UploadMedia.
	StorageProvider string `gorm:"type:varchar(20);default:'local'" json:"storage_provider"`
	// PublicID is the Cloudinary public_id, used to delete the old asset when a document is replaced.
	PublicID        *string        `gorm:"type:varchar(255)" json:"public_id,omitempty"`
	Status          string         `gorm:"type:varchar(50);default:'pending'" json:"status"` // pending/approved/rejected
	RejectionReason *string        `gorm:"type:text" json:"rejection_reason,omitempty"`
	UploadedAt      time.Time      `json:"uploaded_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
	DeletedAt       gorm.DeletedAt `gorm:"index" json:"-"`
}

func (cd *CleanerDocument) BeforeCreate(tx *gorm.DB) error {
	if cd.ID == uuid.Nil {
		cd.ID = uuid.New()
	}
	return nil
}
