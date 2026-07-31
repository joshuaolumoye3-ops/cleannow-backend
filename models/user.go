package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Role string

const (
	RoleClient  Role = "client"
	RoleCleaner Role = "cleaner"
	RoleAdmin   Role = "admin"
)

type User struct {
	ID               uuid.UUID      `gorm:"type:char(36);primaryKey" json:"id"`
	Email            string         `gorm:"type:varchar(255);uniqueIndex;not null" json:"email"`
	PasswordHash     string         `gorm:"type:varchar(255)" json:"-"`
	FullName         string         `gorm:"type:varchar(255);not null" json:"full_name"`
	Phone            string         `gorm:"type:varchar(30)" json:"phone"`
	Role             Role           `gorm:"type:enum('client','cleaner','admin');not null;default:'client'" json:"role"`
	EmailVerified    bool           `gorm:"default:false" json:"email_verified"`
	IsActive         bool           `gorm:"default:true" json:"is_active"`
	SuspensionReason *string        `gorm:"type:text" json:"suspension_reason,omitempty"`
	Provider         string         `gorm:"type:varchar(50);default:'local'" json:"provider"` // local | google | apple
	ProviderID       string         `gorm:"type:varchar(255)" json:"-"`
	ProfilePhotoURL  string         `gorm:"type:varchar(1000)" json:"profile_photo_url"`
	CreatedAt        time.Time      `json:"created_at"`
	UpdatedAt        time.Time      `json:"updated_at"`
	DeletedAt        gorm.DeletedAt `gorm:"index" json:"-"`

	// OTP codes for this user (one-to-many; latest active one is used)
	OTPCodes []OTPCode `gorm:"foreignKey:UserID" json:"-"`

	// Active refresh tokens (allows multi-device logout)
	RefreshTokens []RefreshToken `gorm:"foreignKey:UserID" json:"-"`
}

func (u *User) BeforeCreate(tx *gorm.DB) error {
	if u.ID == uuid.Nil {
		u.ID = uuid.New()
	}
	return nil
}

// OTPCode — separate table so we can have multiple pending OTPs
// (e.g. email-verify + password-reset at the same time) and clean them up easily.
// Storing OTP on the User row would require nullable columns for purpose/expiry
// and makes cleanup messier. A dedicated table is cleaner and more auditable.
type OTPCode struct {
	ID        uint           `gorm:"primaryKey;autoIncrement" json:"-"`
	UserID    uuid.UUID      `gorm:"type:char(36);not null;index" json:"-"`
	Code      string         `gorm:"type:varchar(6);not null" json:"-"`
	Purpose   string         `gorm:"type:varchar(50);not null"` // "email_verify" | "password_reset"
	ExpiresAt time.Time      `gorm:"not null" json:"-"`
	Used      bool           `gorm:"default:false" json:"-"`
	CreatedAt time.Time      `json:"-"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

// RefreshToken — stored so we can invalidate individual tokens (logout)
// or all tokens for a user at once (security wipe).
type RefreshToken struct {
	ID        uint           `gorm:"primaryKey;autoIncrement" json:"-"`
	UserID    uuid.UUID      `gorm:"type:char(36);not null;index" json:"-"`
	TokenHash string         `gorm:"type:varchar(255);not null;uniqueIndex" json:"-"` // bcrypt hash of the raw token
	ExpiresAt time.Time      `gorm:"not null" json:"-"`
	CreatedAt time.Time      `json:"-"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}
