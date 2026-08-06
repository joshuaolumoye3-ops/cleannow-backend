package config

import (
	"fmt"
	"log"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	Port string
	Env  string

	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string

	JWTAccessSecret        string
	JWTRefreshSecret       string
	JWTAccessExpiryMinutes int
	JWTRefreshExpiryDays   int

	AdminBootstrapEmail    string
	AdminBootstrapPassword string

	OTPExpiryMinutes int

	AppBaseURL string

	SMTPHost     string
	SMTPPort     int
	SMTPUser     string
	SMTPPassword string
	SMTPFrom     string

	// Stripe — secret key is used server-side only, to call api.stripe.com.
	// It must never be logged, returned in any API response, or sent to a
	// client. The webhook secret verifies that webhook requests genuinely
	// came from Stripe (HMAC-SHA256 signature), which stops anyone from
	// forging a "payment succeeded" call to unlock a job for cleaners
	// without actually paying.
	StripeSecretKey      string
	StripeWebhookSecret  string
	StripePublishableKey string
	StripeCurrency       string
	CheckoutSuccessURL   string
	CheckoutCancelURL    string
}

var App *Config

func Load() {
	if err := godotenv.Load(); err != nil {
		log.Println("[config] No .env file found, reading from environment")
	}

	App = &Config{
		Port: getEnv("PORT", "8080"),
		Env:  getEnv("ENV", "development"),

		DBHost:     getEnv("DB_HOST", "localhost"),
		DBPort:     getEnv("DB_PORT", "3306"),
		DBUser:     getEnv("DB_USER", "root"),
		DBPassword: getEnv("DB_PASSWORD", ""),
		DBName:     getEnv("DB_NAME", "cleannow"),

		JWTAccessSecret:        mustEnv("JWT_ACCESS_SECRET"),
		JWTRefreshSecret:       mustEnv("JWT_REFRESH_SECRET"),
		JWTAccessExpiryMinutes: getEnvInt("JWT_ACCESS_EXPIRY_MINUTES", 15),
		JWTRefreshExpiryDays:   getEnvInt("JWT_REFRESH_EXPIRY_DAYS", 7),

		AdminBootstrapEmail:    getEnv("ADMIN_BOOTSTRAP_EMAIL", ""),
		AdminBootstrapPassword: getEnv("ADMIN_BOOTSTRAP_PASSWORD", ""),

		OTPExpiryMinutes: getEnvInt("OTP_EXPIRY_MINUTES", 10),

		AppBaseURL: getEnv("APP_BASE_URL", "http://localhost:8080"),

		SMTPHost:     getEnv("SMTP_HOST", ""),
		SMTPPort:     getEnvInt("SMTP_PORT", 465),
		SMTPUser:     getEnv("SMTP_USER", ""),
		SMTPPassword: getEnv("SMTP_PASSWORD", ""),
		SMTPFrom:     getEnv("SMTP_FROM", ""), // no silent fallback — must match SMTP_USER on Hostinger

		StripeSecretKey:      getEnv("STRIPE_SECRET_KEY", ""),
		StripeWebhookSecret:  getEnv("STRIPE_WEBHOOK_SECRET", ""),
		StripePublishableKey: getEnv("STRIPE_PUBLISHABLE_KEY", ""),
		StripeCurrency:       getEnv("STRIPE_CURRENCY", "usd"),
		CheckoutSuccessURL:   getEnv("STRIPE_CHECKOUT_SUCCESS_URL", getEnv("APP_BASE_URL", "http://localhost:8080")+"/payment/success"),
		CheckoutCancelURL:    getEnv("STRIPE_CHECKOUT_CANCEL_URL", getEnv("APP_BASE_URL", "http://localhost:8080")+"/payment/cancel"),
	}

	if App.StripeSecretKey == "" {
		log.Println("[config] WARNING: STRIPE_SECRET_KEY is not set — booking payments will fail until it is configured")
	}
	if App.StripeWebhookSecret == "" {
		log.Println("[config] WARNING: STRIPE_WEBHOOK_SECRET is not set — Stripe webhooks will be rejected until it is configured")
	}

	if App.SMTPHost == "" || App.SMTPUser == "" || App.SMTPPassword == "" || App.SMTPFrom == "" {
		log.Println("[config] WARNING: SMTP settings are incomplete. OTP emails will fail until SMTP_HOST, SMTP_USER, SMTP_PASSWORD, and SMTP_FROM are configured")
	} else {
		if App.SMTPFrom != App.SMTPUser {
			log.Printf("[config] WARNING: SMTP_FROM (%s) does not match SMTP_USER (%s) — Hostinger will likely reject or spam-box these emails", App.SMTPFrom, App.SMTPUser)
		}
		log.Printf("[config] SMTP configured: host=%s port=%d user=%s from=%s", App.SMTPHost, App.SMTPPort, App.SMTPUser, App.SMTPFrom)
	}
}

func (c *Config) DSN() string {
	return fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		c.DBUser, c.DBPassword, c.DBHost, c.DBPort, c.DBName)
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func mustEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		log.Fatalf("[config] required environment variable %q is not set", key)
	}
	return v
}

func getEnvInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		log.Printf("[config] invalid int for %q, using default %d", key, fallback)
		return fallback
	}
	return n
}
