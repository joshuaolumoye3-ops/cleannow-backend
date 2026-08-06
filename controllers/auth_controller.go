package controllers

import (
	"log"
	"net/http"
	"strings"

	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
)

// ── Request structs (validated by gin binding) ─────────────────────────────────

// Request DTOs are defined in dto/auth_dto.go and imported as `dto`.

// ── Handlers ───────────────────────────────────────────────────────────────────

// Register godoc
// POST /api/v1/auth/register
func Register(c *gin.Context) {
	var req dto.RegisterRequest
	if !bindJSON(c, &req) {
		return
	}

	log.Printf("[auth] incoming register: email=%s role=%s full_name=%s first=%s last=%s phone=%s", req.Email, req.Role, req.FullName, req.FirstName, req.LastName, req.Phone)

	if req.FullName == "" {
		if req.FirstName != "" && req.LastName != "" {
			req.FullName = strings.TrimSpace(req.FirstName + " " + req.LastName)
		} else {
			utils.BadRequest(c, "either full_name or both first_name and last_name are required", nil)
			return
		}
	}

	user, emailSent, err := services.Register(dto.RegisterInput{
		Email:    req.Email,
		Password: req.Password,
		FullName: req.FullName,
		Phone:    req.Phone,
		Role:     req.Role,
	})
	if err != nil {
		if err.Error() == "email already registered" {
			utils.Conflict(c, err.Error())
			return
		}
		utils.InternalError(c, "registration failed")
		return
	}

	message := "registered successfully — check your email for the OTP"
	if !emailSent {
		message = "registered successfully — but we couldn't send your verification email, please use resend-otp"
	}

	utils.Success(c, http.StatusCreated, message, gin.H{
		"id":         user.ID,
		"email":      user.Email,
		"email_sent": emailSent,
	})
}

// VerifyEmail godoc
// POST /api/v1/auth/verify-email
func VerifyEmail(c *gin.Context) {
	var req dto.OTPRequest
	if !bindJSON(c, &req) {
		return
	}

	if err := services.VerifyEmail(req.Email, req.OTPCode); err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "email verified successfully", nil)
}

// ResendOTP godoc
// POST /api/v1/auth/resend-otp
func ResendOTP(c *gin.Context) {
	var req dto.ResendOTPRequest
	if !bindJSON(c, &req) {
		return
	}

	purpose := req.Purpose
	if purpose == "" {
		purpose = "email_verify"
	}

	if err := services.ResendOTP(req.Email, purpose); err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "OTP resent — check your email", nil)
}

// VerifyResetCode godoc
// POST /api/v1/auth/verify-reset-code
func VerifyResetCode(c *gin.Context) {
	var req dto.VerifyPasswordResetCodeRequest
	if !bindJSON(c, &req) {
		return
	}

	if err := services.VerifyPasswordResetCode(req.Email, req.OTPCode); err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "OTP confirmed", nil)
}

// Login godoc
// POST /api/v1/auth/login
func Login(c *gin.Context) {
	var req dto.LoginRequest
	if !bindJSON(c, &req) {
		return
	}

	tokens, user, err := services.Login(req.Email, req.Password)
	if err != nil {
		switch err.Error() {
		case "email not verified":
			utils.Fail(c, http.StatusForbidden, err.Error(), nil)
		case "account is disabled":
			utils.Fail(c, http.StatusForbidden, err.Error(), nil)
		default:
			utils.Fail(c, http.StatusUnauthorized, "invalid credentials", nil)
		}
		return
	}

	utils.Success(c, http.StatusOK, "login successful", gin.H{
		"access_token":  tokens.AccessToken,
		"refresh_token": tokens.RefreshToken,
		"user": gin.H{
			"id":             user.ID,
			"email":          user.Email,
			"role":           user.Role,
			"name":           user.FullName,
			"full_name":      user.FullName,
			"phone":          user.Phone,
			"email_verified": user.EmailVerified,
			"is_active":      user.IsActive,
		},
	})
}

// RefreshToken godoc
// POST /api/v1/auth/refresh-token
func RefreshToken(c *gin.Context) {
	var req dto.RefreshRequest
	if !bindJSON(c, &req) {
		return
	}

	accessToken, err := services.RefreshAccessToken(req.RefreshToken)
	if err != nil {
		utils.Unauthorized(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "token refreshed", gin.H{
		"access_token": accessToken,
	})
}

// ForgotPassword godoc
// POST /api/v1/auth/forgot-password
func ForgotPassword(c *gin.Context) {
	var req dto.ForgotPasswordRequest
	if !bindJSON(c, &req) {
		return
	}

	// Always return 200 — don't reveal whether the email exists
	_ = services.ForgotPassword(req.Email)
	utils.Success(c, http.StatusOK, "if that email is registered you will receive a reset code", nil)
}

// ResetPassword godoc
// POST /api/v1/auth/reset-password
func ResetPassword(c *gin.Context) {
	var req dto.ResetPasswordRequest
	if !bindJSON(c, &req) {
		return
	}

	if err := services.ResetPassword(req.Email, req.OTPCode, req.NewPassword); err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "password reset successful", nil)
}

// Logout godoc
// POST /api/v1/auth/logout
func Logout(c *gin.Context) {
	var req dto.LogoutRequest
	if !bindJSON(c, &req) {
		return
	}

	_ = services.Logout(req.RefreshToken) // best-effort
	utils.Success(c, http.StatusOK, "logged out successfully", nil)
}

// GoogleLogin godoc
// POST /api/v1/auth/google
func GoogleLogin(c *gin.Context) {
	var req dto.GoogleLoginRequest
	if !bindJSON(c, &req) {
		return
	}

	tokens, user, err := services.GoogleLogin(req.IDToken)
	if err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "google login successful", socialLoginResponse(tokens, user))
}

// AppleLogin godoc
// POST /api/v1/auth/apple
func AppleLogin(c *gin.Context) {
	var req dto.AppleLoginRequest
	if !bindJSON(c, &req) {
		return
	}

	tokens, user, err := services.AppleLogin(req.IdentityToken)
	if err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "apple login successful", socialLoginResponse(tokens, user))
}

// ── Helpers ────────────────────────────────────────────────────────────────────
// Note: bindJSON and getUserIDFromContext are defined in controllers/helpers.go

func socialLoginResponse(tokens *services.TokenPair, user *models.User) gin.H {
	return gin.H{
		"access_token":  tokens.AccessToken,
		"refresh_token": tokens.RefreshToken,
		"user": gin.H{
			"id":    user.ID,
			"email": user.Email,
			"role":  user.Role,
			"name":  user.FullName,
		},
	}
}
