package dto

import (
	"github.com/cleaners/cleannow-backend/models"
)

// Request DTOs used by controllers (validated via binding tags)
type RegisterRequest struct {
	Email     string      `json:"email"      binding:"required,email"`
	Password  string      `json:"password"   binding:"required,min=8"`
	FirstName string      `json:"first_name" binding:"omitempty"`
	LastName  string      `json:"last_name"  binding:"omitempty"`
	FullName  string      `json:"full_name"  binding:"omitempty,min=2"`
	Phone     string      `json:"phone"      binding:"omitempty"`
	Role      models.Role `json:"role"       binding:"required,oneof=client cleaner"`
}

type OTPRequest struct {
	Email   string `json:"email"    binding:"required,email"`
	OTPCode string `json:"otp_code" binding:"required,len=6,numeric"`
}

type VerifyPasswordResetCodeRequest struct {
	Email   string `json:"email"    binding:"required,email"`
	OTPCode string `json:"otp_code" binding:"required,len=6,numeric"`
}

type ResendOTPRequest struct {
	Email   string `json:"email" binding:"required,email"`
	Purpose string `json:"purpose" binding:"omitempty,oneof=email_verify password_reset"`
}

type LoginRequest struct {
	Email    string `json:"email"    binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

type ForgotPasswordRequest struct {
	Email string `json:"email" binding:"required,email"`
}

type ResetPasswordRequest struct {
	Email       string `json:"email"        binding:"required,email"`
	OTPCode     string `json:"otp_code"     binding:"required,len=6,numeric"`
	NewPassword string `json:"new_password" binding:"required,min=8"`
}

type LogoutRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

type GoogleLoginRequest struct {
	IDToken string `json:"id_token" binding:"required"`
}

type AppleLoginRequest struct {
	IdentityToken string `json:"identity_token" binding:"required"`
}

// Service-level input structs
type RegisterInput struct {
	Email    string      `json:"email"`
	Password string      `json:"password"`
	FullName string      `json:"full_name"`
	Phone    string      `json:"phone"`
	Role     models.Role `json:"role"`
}
