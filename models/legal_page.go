package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// LegalPage stores public-facing legal content that is seeded for development.
// The admin module will later manage version, publication status, and slugs.
// Content is stored as Markdown so the frontend can render rich text consistently.
type LegalPage struct {
	ID          uuid.UUID `gorm:"type:char(36);primaryKey" json:"id"`
	Slug        string    `gorm:"type:varchar(100);uniqueIndex;not null" json:"slug"`
	Title       string    `gorm:"type:varchar(255);not null" json:"title"`
	Content     string    `gorm:"type:longtext;not null" json:"content"`
	Version     int       `gorm:"default:1;not null" json:"version"`
	IsPublished bool      `gorm:"default:true;not null" json:"is_published"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (l *LegalPage) BeforeCreate(tx *gorm.DB) error {
	if l.ID == uuid.Nil {
		l.ID = uuid.New()
	}
	return nil
}
