package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ChatMessage stores booking-scoped chat conversation entries.
// Chat messages are never soft-deleted because they can be used as legal/dispute evidence.
//
// A message may optionally carry a "tag" snapshot referencing the booking it was sent
// about (service name, date, status at time of send). This is denormalized on purpose:
// the tag shown in the chat bubble should never change even if the booking is later
// modified, cancelled, or the service renamed. It also lets us render the tag without
// an extra join/query per message.
type ChatMessage struct {
	ID          uuid.UUID  `gorm:"type:char(36);primaryKey" json:"id"`
	BookingID   uuid.UUID  `gorm:"type:char(36);not null;index:idx_chat_booking_created_at,priority:1;index:idx_chat_booking_is_read" json:"booking_id"`
	SenderID    uuid.UUID  `gorm:"type:char(36);not null;index" json:"sender_id"`
	SenderRole  string     `gorm:"type:enum('client','cleaner');not null" json:"sender_role"`
	Content     string     `gorm:"type:text" json:"content"`
	MessageType string     `gorm:"type:varchar(20);not null;default:'text'" json:"message_type"` // text | image | file
	IsRead      bool       `gorm:"not null;default:false;index:idx_chat_booking_is_read" json:"is_read"`
	ReadAt      *time.Time `json:"read_at,omitempty"`

	// Attachment fields (populated when MessageType is "image" or "file").
	// Files are never stored on our own disk/servers — they are uploaded directly to
	// Cloudinary and only the resulting secure URL + metadata are persisted here.
	FileURL      *string `gorm:"type:varchar(1000)" json:"file_url,omitempty"`
	FileName     *string `gorm:"type:varchar(255)" json:"file_name,omitempty"`
	FileSize     *int64  `json:"file_size,omitempty"`
	FileMimeType *string `gorm:"type:varchar(120)" json:"file_mime_type,omitempty"`
	FilePublicID *string `gorm:"type:varchar(255)" json:"-"` // cloudinary public_id, used for deletion, never exposed

	// Booking tag snapshot — set only on the first message of a "tagged" send.
	// HasBookingTag lets clients distinguish "no tag" from "tag with empty fields".
	HasBookingTag       bool    `gorm:"not null;default:false" json:"has_booking_tag"`
	TagServiceName      *string `gorm:"type:varchar(255)" json:"tag_service_name,omitempty"`
	TagScheduledDate    *string `gorm:"type:varchar(20)" json:"tag_scheduled_date,omitempty"`
	TagScheduledTime    *string `gorm:"type:varchar(20)" json:"tag_scheduled_time,omitempty"`
	TagStatus           *string `gorm:"type:varchar(50)" json:"tag_status,omitempty"`

	CreatedAt time.Time `gorm:"index:idx_chat_booking_created_at,priority:2" json:"created_at"`
}

func (m *ChatMessage) BeforeCreate(tx *gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = uuid.New()
	}
	return nil
}
