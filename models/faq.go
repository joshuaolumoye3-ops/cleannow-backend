package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// FAQ stores public frequently asked questions and answers for client and cleaner help screens.
// The admin module will later manage publication, categories, and ordering.
// Answer is stored as Markdown for flexible future rendering.
type FAQ struct {
	ID           uuid.UUID      `gorm:"type:char(36);primaryKey" json:"id"`
	Question     string         `gorm:"type:varchar(255);not null" json:"question"`
	Answer       string         `gorm:"type:longtext;not null" json:"answer"`
	Category     string         `gorm:"type:varchar(100);index;not null" json:"category"`
	DisplayOrder int            `gorm:"default:0;not null" json:"display_order"`
	IsPublished  bool           `gorm:"default:true;not null" json:"is_published"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `gorm:"index" json:"-"`
}

func (f *FAQ) BeforeCreate(tx *gorm.DB) error {
	if f.ID == uuid.Nil {
		f.ID = uuid.New()
	}
	return nil
}
