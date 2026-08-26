package services

import (
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"net"
	"net/smtp"
	"time"

	"github.com/cleaners/cleannow-backend/config"
	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ── Token types ────────────────────────────────────────────────────────────────

type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

type Claims struct {
	UserID string `json:"user_id"`
	Role   string `json:"role"`
	jwt.RegisteredClaims
}

// ── Register ───────────────────────────────────────────────────────────────────

func Register(input dto.RegisterInput) (*models.User, bool, error) {
	// Check duplicate email
	var existing models.User
	if err := database.DB.Where("email = ?", input.Email).First(&existing).Error; err == nil {
		return nil, false, errors.New("email already registered")
	}

	hash, err := utils.HashPassword(input.Password)
	if err != nil {
		return nil, false, fmt.Errorf("hashing password: %w", err)
	}

	user := &models.User{
		Email:        input.Email,
		PasswordHash: hash,
		FullName:     input.FullName,
		Phone:        input.Phone,
		Role:         input.Role,
		Provider:     "local",
	}

	if err := database.DB.Create(user).Error; err != nil {
		return nil, false, fmt.Errorf("creating user: %w", err)
	}

	// Ensure role-specific profile rows exist so admin & other queries
	// relying on joined tables see sensible defaults immediately after
	// registration. These are non-fatal: registration proceeds even if
	// profile creation/logging fails.
	if user.Role == models.RoleCleaner {
		cp := models.CleanerProfile{UserID: user.ID, Status: "draft"}
		if err := database.DB.Create(&cp).Error; err != nil {
			log.Printf("[auth] failed to create cleaner_profile for user=%s: %v", user.ID.String(), err)
		}
	} else if user.Role == models.RoleClient {
		// create an empty client profile row so later flows (payments, onboarding)
		// can rely on the existence of a ClientProfile record
		clp := models.ClientProfile{UserID: user.ID}
		if err := database.DB.Create(&clp).Error; err != nil {
			log.Printf("[auth] failed to create client_profile for user=%s: %v", user.ID.String(), err)
		}
	}

	// Send OTP for email verification
	emailSent := true
	if err := sendOTP(user, "email_verify"); err != nil {
		// Non-fatal: user created, they can resend
		log.Printf("[auth] failed to send verification OTP to %s: %v", user.Email, err)
		emailSent = false
	}

	return user, emailSent, nil
}

func sendOTP(user *models.User, purpose string) error {
	code, err := utils.GenerateOTP()
	if err != nil {
		return fmt.Errorf("generating OTP: %w", err)
	}

	expiresAt := time.Now().Add(time.Duration(config.App.OTPExpiryMinutes) * time.Minute)
	otp := &models.OTPCode{
		UserID:    user.ID,
		Code:      code,
		Purpose:   purpose,
		ExpiresAt: expiresAt,
	}

	if err := database.DB.Create(otp).Error; err != nil {
		return fmt.Errorf("saving OTP: %w", err)
	}

	subject := otpSubject(purpose)
	body := otpEmailBody(user.FullName, code, purpose)
	if err := sendEmail(user.Email, subject, body); err != nil {
		log.Printf("[auth] ERROR sending OTP email to %s (purpose=%s): %v", user.Email, purpose, err)
		return fmt.Errorf("sending email: %w", err)
	}

	log.Printf("[auth] sent OTP to %s purpose=%s expires=%s", user.Email, purpose, expiresAt.Format(time.RFC3339))
	return nil
}

func otpSubject(purpose string) string {
	switch purpose {
	case "password_reset":
		return "CleanNow password reset code"
	default:
		return "CleanNow email verification code"
	}
}

func otpEmailBody(fullName, code, purpose string) string {
	headline := "Verify your email"
	if purpose == "password_reset" {
		headline = "Reset your password"
	}

	return fmt.Sprintf(`<!doctype html>
<html>
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>%s</title>
</head>
<body style="margin:0;padding:0;background:#f4f7fb;color:#111;font-family:Inter,system-ui,sans-serif;">
  <table width="100%%" cellpadding="0" cellspacing="0" role="presentation">
    <tr>
      <td align="center" style="padding:32px 16px;">
        <table width="600" cellpadding="0" cellspacing="0" style="background:#ffffff;border-radius:24px;overflow:hidden;box-shadow:0 24px 80px rgba(15,23,42,0.08);">
          <tr>
            <td style="padding:32px 40px;">
              <p style="margin:0 0 16px;font-size:20px;font-weight:700;color:#111827;">Hello %s,</p>
              <p style="margin:0 0 24px;font-size:16px;line-height:1.6;color:#475569;">Your %s code is ready. Use it within the next %d minutes to complete your action.</p>
              <div style="display:inline-flex;padding:24px 28px;margin-bottom:28px;background:#f3f4f6;border-radius:18px;letter-spacing:1px;font-size:32px;font-weight:700;color:#111827;">%s</div>
              <p style="margin:0 0 18px;font-size:14px;line-height:1.75;color:#64748b;">If you did not request this, please ignore this message or contact our support team.</p>
              <p style="margin:0;font-size:14px;color:#64748b;">This code expires in %d minutes.</p>
            </td>
          </tr>
          <tr>
            <td style="padding:24px 40px;background:#f8fafc;">
              <p style="margin:0;font-size:14px;color:#94a3b8;">CleanNow • Trusted cleaning services</p>
            </td>
          </tr>
        </table>
      </td>
    </tr>
  </table>
</body>
</html>`, headline, fullName, headline, config.App.OTPExpiryMinutes, code, config.App.OTPExpiryMinutes)
}

func sendEmail(to, subject, htmlBody string) error {
	if config.App.SMTPHost == "" || config.App.SMTPUser == "" || config.App.SMTPPassword == "" || config.App.SMTPFrom == "" {
		return errors.New("SMTP is not configured")
	}

	messageID := fmt.Sprintf("<%s@%s>", uuid.New().String(), config.App.SMTPHost)
	msg := []byte(fmt.Sprintf(
		"From: CleanNow <%s>\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/html; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n%s",
		config.App.SMTPFrom, to, subject, time.Now().Format(time.RFC1123Z), messageID, htmlBody,
	))

	addr := fmt.Sprintf("%s:%d", config.App.SMTPHost, config.App.SMTPPort)
	auth := smtp.PlainAuth("", config.App.SMTPUser, config.App.SMTPPassword, config.App.SMTPHost)

	dialer := &net.Dialer{Timeout: 10 * time.Second}

	var client *smtp.Client

	if config.App.SMTPPort == 465 {
		tlsConfig := &tls.Config{ServerName: config.App.SMTPHost}
		conn, err := tls.DialWithDialer(dialer, "tcp", addr, tlsConfig)
		if err != nil {
			return fmt.Errorf("dialing SMTP (tls): %w", err)
		}
		client, err = smtp.NewClient(conn, config.App.SMTPHost)
		if err != nil {
			conn.Close()
			return fmt.Errorf("creating SMTP client: %w", err)
		}
	} else {
		conn, err := dialer.Dial("tcp", addr)
		if err != nil {
			return fmt.Errorf("dialing SMTP: %w", err)
		}
		client, err = smtp.NewClient(conn, config.App.SMTPHost)
		if err != nil {
			conn.Close()
			return fmt.Errorf("creating SMTP client: %w", err)
		}
		if ok, _ := client.Extension("STARTTLS"); ok {
			tlsConfig := &tls.Config{ServerName: config.App.SMTPHost}
			if err := client.StartTLS(tlsConfig); err != nil {
				client.Close()
				return fmt.Errorf("starting TLS: %w", err)
			}
		}
	}
	defer client.Close()

	if err := client.Auth(auth); err != nil {
		return fmt.Errorf("authenticating SMTP: %w", err)
	}
	if err := client.Mail(config.App.SMTPFrom); err != nil {
		return fmt.Errorf("setting sender: %w", err)
	}
	if err := client.Rcpt(to); err != nil {
		return fmt.Errorf("setting recipient: %w", err)
	}

	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("getting SMTP data writer: %w", err)
	}
	if _, err := w.Write(msg); err != nil {
		return fmt.Errorf("writing SMTP message: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("closing SMTP message: %w", err)
	}
	return client.Quit()
}

// ── Verify Email ───────────────────────────────────────────────────────────────

func VerifyEmail(email, code string) error {
	user, err := findUserByEmail(email)
	if err != nil {
		return errors.New("user not found")
	}
	if user.EmailVerified {
		return errors.New("email already verified")
	}
	return consumeOTP(user, code, "email_verify")
}

// ── Resend OTP ─────────────────────────────────────────────────────────────────

func ResendOTP(email, purpose string) error {
	user, err := findUserByEmail(email)
	if err != nil {
		return errors.New("user not found")
	}
	return sendOTP(user, purpose)
}

// ── Login ──────────────────────────────────────────────────────────────────────

func Login(email, password string) (*TokenPair, *models.User, error) {
	user, err := findUserByEmail(email)
	if err != nil {
		return nil, nil, errors.New("invalid credentials")
	}
	if !utils.CheckPasswordHash(password, user.PasswordHash) {
		return nil, nil, errors.New("invalid credentials")
	}
	if !user.EmailVerified {
		return nil, nil, errors.New("email not verified")
	}
	if !user.IsActive {
		return nil, nil, errors.New("account suspended. contact support")
	}

	tokens, err := generateTokenPair(user)
	if err != nil {
		return nil, nil, fmt.Errorf("generating tokens: %w", err)
	}
	return tokens, user, nil
}

// ── Refresh Token ──────────────────────────────────────────────────────────────

func RefreshAccessToken(rawRefreshToken string) (string, error) {
	claims, err := parseToken(rawRefreshToken, config.App.JWTRefreshSecret)
	if err != nil {
		return "", errors.New("invalid or expired refresh token")
	}

	tokenHash := utils.HashToken(rawRefreshToken)
	var stored models.RefreshToken
	if err := database.DB.
		Where("token_hash = ? AND expires_at > ?", tokenHash, time.Now()).
		First(&stored).Error; err != nil {
		return "", errors.New("refresh token not found or revoked")
	}

	userID, err := uuid.Parse(claims.UserID)
	if err != nil {
		return "", errors.New("invalid token claims")
	}

	var user models.User
	if err := database.DB.First(&user, "id = ?", userID).Error; err != nil {
		return "", errors.New("user not found")
	}

	return generateAccessToken(&user)
}

// ── Forgot Password ────────────────────────────────────────────────────────────

func ForgotPassword(email string) error {
	user, err := findUserByEmail(email)
	if err != nil {
		// Return nil intentionally: don't leak whether the email exists
		log.Printf("[auth] forgot-password: no user found for %s", email)
		return nil
	}
	return sendOTP(user, "password_reset")
}

// ── Reset Password ─────────────────────────────────────────────────────────────

func ResetPassword(email, code, newPassword string) error {
	user, err := findUserByEmail(email)
	if err != nil {
		return errors.New("user not found")
	}
	if err := consumeOTP(user, code, "password_reset"); err != nil {
		return err
	}
	hash, err := utils.HashPassword(newPassword)
	if err != nil {
		return fmt.Errorf("hashing password: %w", err)
	}
	return database.DB.Model(user).Update("password_hash", hash).Error
}

// ── Verify Password Reset Code ─────────────────────────────────────────────────

func VerifyPasswordResetCode(email, code string) error {
	user, err := findUserByEmail(email)
	if err != nil {
		return errors.New("user not found")
	}

	var otp models.OTPCode
	err = database.DB.
		Where("user_id = ? AND code = ? AND purpose = ? AND used = false AND expires_at > ?", user.ID, code, "password_reset", time.Now()).
		First(&otp).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errors.New("invalid or expired OTP")
	}
	if err != nil {
		return fmt.Errorf("looking up reset OTP: %w", err)
	}

	return nil
}

// ── Logout ─────────────────────────────────────────────────────────────────────

func Logout(rawRefreshToken string) error {
	tokenHash := utils.HashToken(rawRefreshToken)
	return database.DB.
		Where("token_hash = ?", tokenHash).
		Delete(&models.RefreshToken{}).Error
}

// ── Google Login ───────────────────────────────────────────────────────────────

type SocialUserInfo struct {
	Email    string
	FullName string
	ID       string // Provider's unique ID
}

func GoogleLogin(idToken string) (*TokenPair, *models.User, error) {
	// TODO: integrate real provider — verify idToken with Google's tokeninfo endpoint
	// and extract email, name, sub (google user id).
	log.Printf("[auth] [TODO] verify Google id_token: %s", idToken)
	info := &SocialUserInfo{
		Email:    "google-stub@example.com",
		FullName: "Google User",
		ID:       "google-stub-id-123",
	}
	return upsertSocialUser(info, "google")
}

// ── Apple Login ────────────────────────────────────────────────────────────────

func AppleLogin(identityToken string) (*TokenPair, *models.User, error) {
	// TODO: integrate real provider — verify identity_token with Apple's public keys (JWKS),
	// extract email, sub (apple user id).
	log.Printf("[auth] [TODO] verify Apple identity_token: %s", identityToken)
	info := &SocialUserInfo{
		Email:    "apple-stub@example.com",
		FullName: "Apple User",
		ID:       "apple-stub-id-456",
	}
	return upsertSocialUser(info, "apple")
}

// ── Internal helpers ───────────────────────────────────────────────────────────

func findUserByEmail(email string) (*models.User, error) {
	var user models.User
	if err := database.DB.Where("email = ?", email).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func consumeOTP(user *models.User, code, purpose string) error {
	var otp models.OTPCode
	err := database.DB.
		Where("user_id = ? AND code = ? AND purpose = ? AND used = false AND expires_at > ?",
			user.ID, code, purpose, time.Now()).
		First(&otp).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errors.New("invalid or expired OTP")
	}
	if err != nil {
		return fmt.Errorf("looking up OTP: %w", err)
	}

	// Mark OTP as used
	if err := database.DB.Model(&otp).Update("used", true).Error; err != nil {
		return fmt.Errorf("marking OTP used: %w", err)
	}

	// For email verification, flip the flag on the user
	if purpose == "email_verify" {
		if err := database.DB.Model(user).Update("email_verified", true).Error; err != nil {
			return fmt.Errorf("updating email_verified: %w", err)
		}
	}

	return nil
}

func generateTokenPair(user *models.User) (*TokenPair, error) {
	accessToken, err := generateAccessToken(user)
	if err != nil {
		return nil, err
	}

	cfg := config.App
	refreshExpiry := time.Now().Add(time.Duration(cfg.JWTRefreshExpiryDays) * 24 * time.Hour)

	refreshClaims := Claims{
		UserID: user.ID.String(),
		Role:   string(user.Role),
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(refreshExpiry),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Subject:   user.ID.String(),
		},
	}
	rawRefresh, err := jwt.NewWithClaims(jwt.SigningMethodHS256, refreshClaims).
		SignedString([]byte(cfg.JWTRefreshSecret))
	if err != nil {
		return nil, err
	}

	// Persist refresh token hash
	stored := &models.RefreshToken{
		UserID:    user.ID,
		TokenHash: utils.HashToken(rawRefresh),
		ExpiresAt: refreshExpiry,
	}
	if err := database.DB.Create(stored).Error; err != nil {
		return nil, fmt.Errorf("storing refresh token: %w", err)
	}

	return &TokenPair{AccessToken: accessToken, RefreshToken: rawRefresh}, nil
}

func generateAccessToken(user *models.User) (string, error) {
	cfg := config.App
	expiry := time.Now().Add(time.Duration(cfg.JWTAccessExpiryMinutes) * time.Minute)

	claims := Claims{
		UserID: user.ID.String(),
		Role:   string(user.Role),
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expiry),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Subject:   user.ID.String(),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).
		SignedString([]byte(cfg.JWTAccessSecret))
}

func parseToken(tokenStr, secret string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return []byte(secret), nil
	})
	if err != nil || !token.Valid {
		return nil, errors.New("invalid token")
	}
	claims, ok := token.Claims.(*Claims)
	if !ok {
		return nil, errors.New("invalid claims")
	}
	return claims, nil
}

// ParseAccessToken is exported for use by middleware to validate access tokens.
func ParseAccessToken(tokenStr, secret string) (*Claims, error) {
	return parseToken(tokenStr, secret)
}

func upsertSocialUser(info *SocialUserInfo, provider string) (*TokenPair, *models.User, error) {
	var user models.User
	err := database.DB.
		Where("provider = ? AND provider_id = ?", provider, info.ID).
		First(&user).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		// New social user — check if email already exists under a different provider
		var byEmail models.User
		if emailErr := database.DB.Where("email = ?", info.Email).First(&byEmail).Error; emailErr == nil {
			return nil, nil, errors.New("email already registered with a different login method")
		}
		user = models.User{
			Email:         info.Email,
			FullName:      info.FullName,
			Role:          models.RoleClient,
			Provider:      provider,
			ProviderID:    info.ID,
			EmailVerified: true,
			IsActive:      true,
		}
		if err := database.DB.Create(&user).Error; err != nil {
			return nil, nil, fmt.Errorf("creating social user: %w", err)
		}
	} else if err != nil {
		return nil, nil, fmt.Errorf("looking up social user: %w", err)
	}

	if !user.IsActive {
		return nil, nil, errors.New("account is disabled")
	}

	tokens, err := generateTokenPair(&user)
	if err != nil {
		return nil, nil, fmt.Errorf("generating tokens: %w", err)
	}
	return tokens, &user, nil
}
