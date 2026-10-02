package services

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/cleaners/cleannow-backend/config"
	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func TestIncrementClientTotalSpent(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("opening sqlite db: %v", err)
	}

	if err := db.AutoMigrate(&models.ClientProfile{}); err != nil {
		t.Fatalf("migrating client profile: %v", err)
	}

	clientID := uuid.New()
	tx := db.Begin()
	defer tx.Rollback()

	if err := incrementClientTotalSpent(tx, clientID, 1250); err != nil {
		t.Fatalf("incrementing total spent first time: %v", err)
	}
	if err := incrementClientTotalSpent(tx, clientID, 250); err != nil {
		t.Fatalf("incrementing total spent second time: %v", err)
	}

	var profile models.ClientProfile
	if err := tx.Where("user_id = ?", clientID).First(&profile).Error; err != nil {
		t.Fatalf("fetching client profile after increment: %v", err)
	}

	if profile.TotalSpent != 1500 {
		t.Fatalf("client total spent = %d, want 1500", profile.TotalSpent)
	}
}

func TestNormalizeCancellationReason(t *testing.T) {
	if got := normalizeCancellationReason("  schedule conflict  "); got != "schedule conflict" {
		t.Fatalf("normalizeCancellationReason() = %q, want %q", got, "schedule conflict")
	}

	if got := normalizeCancellationReason(""); got != "" {
		t.Fatalf("normalizeCancellationReason() = %q, want empty string", got)
	}
}

func TestIsClientReschedulableBookingStatus(t *testing.T) {
	for _, status := range []string{
		string(dto.BookingStatusPaymentHeld),
		string(dto.BookingStatusMatching),
		string(dto.BookingStatusNotified),
		string(dto.BookingStatusUnassignedAdminEsc),
		string(dto.BookingStatusConfirmed),
	} {
		if !isClientReschedulableBookingStatus(status) {
			t.Errorf("status %q should be reschedulable before work starts", status)
		}
	}
	for _, status := range []string{
		string(dto.BookingStatusDraft),
		string(dto.BookingStatusPendingPayment),
		string(dto.BookingStatusInProgress),
		string(dto.BookingStatusCompleted),
		string(dto.BookingStatusCancelledFullRefund),
	} {
		if isClientReschedulableBookingStatus(status) {
			t.Errorf("status %q must not be reschedulable", status)
		}
	}
}

func TestIsSettledPaymentStatus(t *testing.T) {
	for _, status := range []string{PaymentStatusHeld, PaymentStatusCaptured} {
		if !isSettledPaymentStatus(status) {
			t.Errorf("payment status %q should allow rescheduling", status)
		}
	}
	for _, status := range []string{PaymentStatusPending, PaymentStatusFailed, PaymentStatusRefunded, ""} {
		if isSettledPaymentStatus(status) {
			t.Errorf("payment status %q must not allow rescheduling", status)
		}
	}
}

func TestUnassignedBookingReminderDueWindow(t *testing.T) {
	loc := time.UTC
	now := time.Date(2026, time.October, 1, 12, 0, 0, 0, loc)
	tests := []struct {
		name       string
		hoursAhead int
		status     string
		assigned   bool
		wantDue    bool
	}{
		{name: "within 24 hours", hoursAhead: 12, status: string(dto.BookingStatusMatching), wantDue: true},
		{name: "at 24 hours", hoursAhead: 24, status: string(dto.BookingStatusNotified), wantDue: true},
		{name: "outside 24 hours", hoursAhead: 25, status: string(dto.BookingStatusMatching), wantDue: false},
		{name: "already passed", hoursAhead: -1, status: string(dto.BookingStatusMatching), wantDue: false},
		{name: "wrong status", hoursAhead: 12, status: string(dto.BookingStatusDraft), wantDue: false},
		{name: "cleaner assigned", hoursAhead: 12, status: string(dto.BookingStatusMatching), assigned: true, wantDue: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scheduled := now.Add(time.Duration(tt.hoursAhead) * time.Hour)
			var cleanerID *uuid.UUID
			if tt.assigned {
				id := uuid.New()
				cleanerID = &id
			}
			booking := &models.Booking{
				Status: tt.status, CleanerID: cleanerID,
				ScheduledDate: time.Date(scheduled.Year(), scheduled.Month(), scheduled.Day(), 0, 0, 0, 0, loc),
				ScheduledTime: scheduled.Format("15:04"),
			}
			got, err := isUnassignedBookingReminderDue(booking, now, loc)
			if err != nil {
				t.Fatalf("isUnassignedBookingReminderDue() error = %v", err)
			}
			if got != tt.wantDue {
				t.Fatalf("isUnassignedBookingReminderDue() = %v, want %v", got, tt.wantDue)
			}
		})
	}
}

func TestNormalizeBookingExtras(t *testing.T) {
	t.Run("nil extras become nil", func(t *testing.T) {
		if got := normalizeBookingExtras(nil); got != nil {
			t.Fatalf("expected nil extras, got %#v", got)
		}
	})

	t.Run("empty extras become nil", func(t *testing.T) {
		if got := normalizeBookingExtras([]dto.BookingExtraRequest{}); got != nil {
			t.Fatalf("expected nil extras, got %#v", got)
		}
	})

	t.Run("valid extras preserved", func(t *testing.T) {
		input := []dto.BookingExtraRequest{{ServiceExtraID: "11111111-1111-1111-1111-111111111111", Quantity: 1}}
		got := normalizeBookingExtras(input)
		if len(got) != 1 {
			t.Fatalf("expected one extra, got %d", len(got))
		}
		if got[0].Quantity != 1 {
			t.Fatalf("expected quantity 1, got %d", got[0].Quantity)
		}
	})
}

func TestBookingOccurrencePaidState(t *testing.T) {
	paidPaymentID := uuid.New()

	if !bookingOccurrencePaidState(string(dto.BookingStatusPaymentHeld), nil) {
		t.Fatal("PaymentHeld booking should count as paid")
	}
	if !bookingOccurrencePaidState(string(dto.BookingStatusPendingPayment), &paidPaymentID) {
		t.Fatal("A booking with a payment record should count as paid even if status is still pending")
	}
	if bookingOccurrencePaidState(string(dto.BookingStatusDraft), nil) {
		t.Fatal("Draft booking should remain unpaid")
	}
	if bookingOccurrencePaidState(string(dto.BookingStatusPendingPayment), nil) {
		t.Fatal("Pending payment booking should not be treated as paid")
	}
}

func TestResolveBookingAutoFundSettings(t *testing.T) {
	enabled, leadHours := resolveBookingAutoFundSettings(dto.CreateBookingRequest{Frequency: "weekly", AutoFundEnabled: true, AutoFundLeadHours: 2}, 24)
	if !enabled {
		t.Fatal("auto fund should be enabled for recurring frequencies")
	}
	if leadHours != 2 {
		t.Fatalf("lead hours = %d, want 2", leadHours)
	}

	enabled, leadHours = resolveBookingAutoFundSettings(dto.CreateBookingRequest{Frequency: "custom", AutoFundEnabled: true, AutoFundLeadHours: 2}, 24)
	if enabled {
		t.Fatal("custom bookings must not use auto-fund")
	}
	if leadHours != 0 {
		t.Fatalf("custom lead hours = %d, want 0", leadHours)
	}

	enabled, leadHours = resolveBookingAutoFundSettings(dto.CreateBookingRequest{}, 24)
	if enabled {
		t.Fatal("auto fund should stay off when not requested")
	}
	if leadHours != 0 {
		t.Fatalf("disabled lead hours = %d, want 0", leadHours)
	}
}

func TestBookingAutoFundDueWindow(t *testing.T) {
	now := time.Date(2026, time.September, 15, 12, 0, 0, 0, time.UTC)
	scheduled := time.Date(2026, time.September, 16, 10, 0, 0, 0, time.UTC)
	booking := models.Booking{AutoFundEnabled: true, AutoFundLeadHours: 24}
	if !bookingAutoFundDue(booking, scheduled, now) {
		t.Fatal("booking should be due once it is within the 24-hour lead window")
	}

	booking = models.Booking{AutoFundEnabled: true, AutoFundLeadHours: 2}
	now = time.Date(2026, time.September, 15, 13, 0, 0, 0, time.UTC)
	scheduled = time.Date(2026, time.September, 15, 15, 0, 0, 0, time.UTC)
	if !bookingAutoFundDue(booking, scheduled, now) {
		t.Fatal("booking should be due once it is within the 2-hour lead window")
	}

	booking = models.Booking{AutoFundEnabled: true, AutoFundLeadHours: 2}
	now = time.Date(2026, time.September, 15, 11, 0, 0, 0, time.UTC)
	scheduled = time.Date(2026, time.September, 15, 15, 0, 0, 0, time.UTC)
	if bookingAutoFundDue(booking, scheduled, now) {
		t.Fatal("booking should not be due before the lead window opens")
	}
}

func TestGenerateUpcomingBookingsSkipsCancelledSeries(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("opening sqlite db: %v", err)
	}
	if err := db.AutoMigrate(&models.Service{}, &models.RecurringSeries{}, &models.Booking{}); err != nil {
		t.Fatalf("migrating models: %v", err)
	}

	originalDB := database.DB
	database.DB = db
	defer func() { database.DB = originalDB }()

	serviceID := uuid.New()
	if err := db.Create(&models.Service{ID: serviceID, Name: "Deep Cleaning", BasePrice: 15000, IsActive: true}).Error; err != nil {
		t.Fatalf("creating service: %v", err)
	}

	seriesID := uuid.New()
	if err := db.Create(&models.RecurringSeries{
		ID:                 seriesID,
		ClientID:           uuid.New(),
		ServiceID:          serviceID,
		AddressID:          uuid.New(),
		Frequency:          "weekly",
		DayOfWeek:          int(time.Monday),
		PreferredTime:      "10:00",
		ExtrasSnapshot:     "[]",
		Status:             models.RecurringSeriesStatusCancelled,
		NextGenerationDate: time.Now().AddDate(0, 0, 1),
		AutoFundEnabled:    true,
		AutoFundLeadHours:  24,
	}).Error; err != nil {
		t.Fatalf("creating cancelled recurring series: %v", err)
	}

	if err := GenerateUpcomingBookings(seriesID.String(), 1, db); err != nil {
		t.Fatalf("cancelled series should not fail generation check: %v", err)
	}

	var count int64
	if err := db.Model(&models.Booking{}).Where("recurring_series_id = ?", seriesID).Count(&count).Error; err != nil {
		t.Fatalf("counting bookings: %v", err)
	}
	if count != 0 {
		t.Fatalf("cancelled recurring series must not generate new booking occurrences; got %d", count)
	}
}

func TestBookingStatusAfterReview(t *testing.T) {
	tests := []struct {
		name   string
		status string
		want   string
		ok     bool
	}{
		{name: "reviewing becomes completed", status: string(dto.BookingStatusReviewing), want: string(dto.BookingStatusCompleted), ok: true},
		{name: "reviewed becomes completed", status: string(dto.BookingStatusReviewed), want: string(dto.BookingStatusCompleted), ok: true},
		{name: "unsupported status", status: string(dto.BookingStatusInProgress), want: "", ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := bookingStatusAfterReview(tt.status)
			if ok != tt.ok || got != tt.want {
				t.Fatalf("bookingStatusAfterReview(%q) = (%q, %v), want (%q, %v)", tt.status, got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestBookingStatusesForFilter(t *testing.T) {
	t.Run("upcoming includes notified and paid statuses", func(t *testing.T) {
		got := bookingStatusesForFilter("upcoming")
		want := []string{
			string(dto.BookingStatusDraft),
			string(dto.BookingStatusPendingPayment),
			string(dto.BookingStatusPaymentHeld),
			string(dto.BookingStatusMatching),
			string(dto.BookingStatusNotified),
			string(dto.BookingStatusUnassignedAdminEsc),
			string(dto.BookingStatusConfirmed),
			string(dto.BookingStatusOnTheWay),
			string(dto.BookingStatusInProgress),
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("bookingStatusesForFilter(upcoming) = %v, want %v", got, want)
		}
	})

	t.Run("past and cancelled filters stay stable", func(t *testing.T) {
		if got := bookingStatusesForFilter("past"); !reflect.DeepEqual(got, []string{string(dto.BookingStatusCompleted), string(dto.BookingStatusReviewing), string(dto.BookingStatusReviewed)}) {
			t.Fatalf("bookingStatusesForFilter(past) = %v", got)
		}

		if got := bookingStatusesForFilter("cancelled"); !reflect.DeepEqual(got, []string{string(dto.BookingStatusCancelledFullRefund), string(dto.BookingStatusCancelledWithFee), string(dto.BookingStatusBookingExpired)}) {
			t.Fatalf("bookingStatusesForFilter(cancelled) = %v", got)
		}
	})
}

func TestListBookingsIncludesCleanerAndRecurringMetadata(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("opening sqlite db: %v", err)
	}
	if err := db.AutoMigrate(&models.Service{}, &models.Booking{}); err != nil {
		t.Fatalf("migrating models: %v", err)
	}
	if err := db.Exec(`CREATE TABLE users (
		id TEXT PRIMARY KEY,
		email TEXT NOT NULL,
		password_hash TEXT,
		full_name TEXT NOT NULL,
		phone TEXT,
		role TEXT NOT NULL DEFAULT 'client',
		email_verified INTEGER DEFAULT 0,
		is_active INTEGER DEFAULT 1,
		suspension_reason TEXT,
		provider TEXT DEFAULT 'local',
		provider_id TEXT,
		profile_photo_url TEXT,
		created_at DATETIME,
		updated_at DATETIME,
		deleted_at DATETIME
	)`).Error; err != nil {
		t.Fatalf("creating users table: %v", err)
	}
	if err := db.Exec(`CREATE TABLE client_profiles (
		id CHAR(36) PRIMARY KEY,
		user_id CHAR(36) NOT NULL,
		total_spent INTEGER NOT NULL DEFAULT 0
	)`).Error; err != nil {
		t.Fatalf("creating client_profiles table: %v", err)
	}
	originalDB := database.DB
	database.DB = db
	defer func() { database.DB = originalDB }()

	clientID := uuid.New()
	cleanerID := uuid.New()
	seriesID := uuid.New()
	serviceID := uuid.New()

	if err := db.Create(&models.User{ID: cleanerID, Email: "cleaner@example.com", FullName: "Maria Silva", Role: models.RoleCleaner}).Error; err != nil {
		t.Fatalf("creating cleaner user: %v", err)
	}
	if err := db.Create(&models.Service{ID: serviceID, Name: "Deep Cleaning", BasePrice: 15000, IsActive: true}).Error; err != nil {
		t.Fatalf("creating service: %v", err)
	}
	if err := db.Create(&models.Booking{
		ID:                uuid.New(),
		ClientID:          clientID,
		CleanerID:         &cleanerID,
		ServiceID:         serviceID,
		AddressID:         uuid.New(),
		RecurringSeriesID: &seriesID,
		Status:            string(dto.BookingStatusConfirmed),
		Frequency:         "weekly",
		ScheduledDate:     time.Now().AddDate(0, 0, 2),
		ScheduledTime:     "10:00",
		TotalPrice:        12345,
		BasePrice:         12000,
		ExtrasTotal:       0,
		PromoDiscount:     0,
		BringOwnSupplies:  false,
		CustomDates:       "[]",
	}).Error; err != nil {
		t.Fatalf("creating booking: %v", err)
	}

	resp, err := ListBookings(clientID, "upcoming", 1, 20)
	if err != nil {
		t.Fatalf("listing bookings: %v", err)
	}
	if len(resp.Items) != 1 {
		t.Fatalf("expected 1 booking, got %d", len(resp.Items))
	}
	if resp.Items[0].CleanerName != "Maria Silva" {
		t.Fatalf("cleaner name = %q, want %q", resp.Items[0].CleanerName, "Maria Silva")
	}
	if resp.Items[0].RecurringSeriesID == nil || *resp.Items[0].RecurringSeriesID != seriesID.String() {
		t.Fatalf("recurring_series_id = %#v, want %q", resp.Items[0].RecurringSeriesID, seriesID.String())
	}
}

func TestGetBookingCleanerSummaryFallsBackToUserPhoto(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("opening sqlite db: %v", err)
	}
	if err := db.AutoMigrate(&models.CleanerProfile{}); err != nil {
		t.Fatalf("migrating models: %v", err)
	}
	if err := db.Exec(`CREATE TABLE users (
		id TEXT PRIMARY KEY,
		email TEXT NOT NULL,
		password_hash TEXT,
		full_name TEXT NOT NULL,
		phone TEXT,
		role TEXT NOT NULL DEFAULT 'client',
		email_verified INTEGER DEFAULT 0,
		is_active INTEGER DEFAULT 1,
		suspension_reason TEXT,
		provider TEXT DEFAULT 'local',
		provider_id TEXT,
		profile_photo_url TEXT,
		created_at DATETIME,
		updated_at DATETIME,
		deleted_at DATETIME
	)`).Error; err != nil {
		t.Fatalf("creating users table: %v", err)
	}
	originalDB := database.DB
	database.DB = db
	defer func() { database.DB = originalDB }()

	cleanerID := uuid.New()
	photoURL := "https://cdn.example.com/cleaner.jpg"
	if err := db.Create(&models.User{ID: cleanerID, Email: "fallback@example.com", FullName: "Alex Jones", ProfilePhotoURL: photoURL, Role: models.RoleCleaner}).Error; err != nil {
		t.Fatalf("creating user: %v", err)
	}

	summary, err := getBookingCleanerSummary(cleanerID)
	if err != nil {
		t.Fatalf("getBookingCleanerSummary: %v", err)
	}
	if summary.ProfilePhotoURL == nil || *summary.ProfilePhotoURL != photoURL {
		t.Fatalf("ProfilePhotoURL = %#v, want %q", summary.ProfilePhotoURL, photoURL)
	}
}

func TestEvaluateCancellationUsesConfiguredEarlyAndLateBands(t *testing.T) {
	now := time.Date(2026, time.November, 1, 0, 0, 0, 0, time.UTC)
	settings := &models.PlatformSettings{
		Timezone:                     "UTC",
		EarlyCancellationWindowHours: 24,
		EarlyCancellationFeeAmount:   "50.00",
		LateCancellationWindowHours:  2000,
		LateCancellationFeeAmount:    "70.00",
	}

	tests := []struct {
		name       string
		hoursUntil int
		paidAmount int64
		wantRefund int64
		wantFee    int64
		wantStatus string
	}{
		{name: "early fee inside early window", hoursUntil: 12, paidAmount: 200, wantRefund: 150, wantFee: 50, wantStatus: string(dto.BookingStatusCancelledWithFee)},
		{name: "no fee between windows", hoursUntil: 100, paidAmount: 200, wantRefund: 200, wantFee: 0, wantStatus: string(dto.BookingStatusCancelledFullRefund)},
		{name: "late fee beyond late window", hoursUntil: 2001, paidAmount: 200, wantRefund: 130, wantFee: 70, wantStatus: string(dto.BookingStatusCancelledWithFee)},
		{name: "fee is capped at payment", hoursUntil: 12, paidAmount: 30, wantRefund: 0, wantFee: 30, wantStatus: string(dto.BookingStatusCancelledWithFee)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			booking := &models.Booking{Status: string(dto.BookingStatusConfirmed), ScheduledDate: now.Add(time.Duration(tt.hoursUntil) * time.Hour), ScheduledTime: now.Add(time.Duration(tt.hoursUntil) * time.Hour).Format("15:04")}
			canCancel, status, refundAmount, feeDeducted, _, err := evaluateCancellationPolicy(booking, tt.paidAmount, settings, now, false)
			if err != nil {
				t.Fatalf("evaluateCancellationPolicy() error = %v", err)
			}
			if !canCancel || status != tt.wantStatus || refundAmount != tt.wantRefund || feeDeducted != tt.wantFee {
				t.Fatalf("policy = (%v, %q, %d, %d), want (true, %q, %d, %d)", canCancel, status, refundAmount, feeDeducted, tt.wantStatus, tt.wantRefund, tt.wantFee)
			}
		})
	}
}

func TestEvaluateCancellationWaivesOnlyFirstCancellation(t *testing.T) {
	now := time.Date(2026, time.November, 1, 0, 0, 0, 0, time.UTC)
	booking := &models.Booking{Status: string(dto.BookingStatusConfirmed), ScheduledDate: now.Add(12 * time.Hour), ScheduledTime: now.Add(12 * time.Hour).Format("15:04")}
	settings := &models.PlatformSettings{Timezone: "UTC", EarlyCancellationWindowHours: 24, EarlyCancellationFeeAmount: "50.00", LateCancellationWindowHours: 2000, LateCancellationFeeAmount: "70.00", WaiveFirstCancellation: true}

	canCancel, status, refundAmount, feeDeducted, _, err := evaluateCancellationPolicy(booking, 200, settings, now, true)
	if err != nil {
		t.Fatalf("evaluateCancellationPolicy() error = %v", err)
	}
	if !canCancel || status != string(dto.BookingStatusCancelledFullRefund) || refundAmount != 200 || feeDeducted != 0 {
		t.Fatalf("first cancellation policy = (%v, %q, %d, %d), want full refund of 200", canCancel, status, refundAmount, feeDeducted)
	}

	_, status, refundAmount, feeDeducted, _, err = evaluateCancellationPolicy(booking, 200, settings, now, false)
	if err != nil {
		t.Fatalf("evaluateCancellationPolicy() after waiver used error = %v", err)
	}
	if status != string(dto.BookingStatusCancelledWithFee) || refundAmount != 150 || feeDeducted != 50 {
		t.Fatalf("subsequent cancellation policy = (%q, %d, %d), want (%q, 150, 50)", status, refundAmount, feeDeducted, string(dto.BookingStatusCancelledWithFee))
	}
}

func TestCancelBookingRefundsThroughStripeAndRejectsReplay(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("opening sqlite db: %v", err)
	}
	if err := db.AutoMigrate(
		&models.PlatformSettings{}, &models.Booking{},
		&models.Payment{}, &models.Refund{}, &models.BookingStatusLog{}, &models.Notification{},
		&models.NotificationSettings{},
	); err != nil {
		t.Fatalf("migrating models: %v", err)
	}
	if err := db.Exec(`CREATE TABLE users (
		id CHAR(36) PRIMARY KEY,
		email TEXT NOT NULL,
		password_hash TEXT,
		full_name TEXT NOT NULL,
		phone TEXT,
		role TEXT NOT NULL,
		email_verified BOOLEAN,
		is_active BOOLEAN,
		suspension_reason TEXT,
		provider TEXT,
		provider_id TEXT,
		profile_photo_url TEXT,
		created_at DATETIME,
		updated_at DATETIME,
		deleted_at DATETIME
	)`).Error; err != nil {
		t.Fatalf("creating users table: %v", err)
	}
	if err := db.Exec(`CREATE TABLE client_profiles (
		id CHAR(36) PRIMARY KEY,
		user_id CHAR(36) NOT NULL,
		total_spent INTEGER NOT NULL DEFAULT 0
	)`).Error; err != nil {
		t.Fatalf("creating client_profiles table: %v", err)
	}

	originalDB := database.DB
	database.DB = db
	defer func() { database.DB = originalDB }()

	stripeRequestCount := 0
	stripeServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		stripeRequestCount++
		if r.URL.Path != "/v1/refunds" {
			t.Errorf("Stripe path = %q, want /v1/refunds", r.URL.Path)
		}
		if got := r.Header.Get("Idempotency-Key"); got == "" {
			t.Error("Stripe request is missing its idempotency key")
		}
		if err := r.ParseForm(); err != nil {
			t.Errorf("parsing Stripe request: %v", err)
		}
		if got := r.Form.Get("amount"); got != "13000" {
			t.Errorf("Stripe refund amount = %q, want 13000 cents", got)
		}
		if got := r.Form.Get("payment_intent"); got != "pi_cancel_test" {
			t.Errorf("Stripe payment_intent = %q, want pi_cancel_test", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"id":"re_cancel_test"}`)
	}))
	defer stripeServer.Close()

	originalStripeAPIBase := stripeAPIBase
	stripeAPIBase = stripeServer.URL + "/v1"
	defer func() { stripeAPIBase = originalStripeAPIBase }()
	originalAppConfig := config.App
	config.App = &config.Config{}
	config.App.StripeSecretKey = "sk_test_cancellation"
	config.App.StripeCurrency = "eur"
	defer func() { config.App = originalAppConfig }()

	clientID := uuid.New()
	if err := db.Exec("INSERT INTO users (id, email, full_name, role) VALUES (?, ?, ?, ?)", clientID, "cancel-test@example.com", "Cancel Test", string(models.RoleClient)).Error; err != nil {
		t.Fatalf("creating client: %v", err)
	}
	if err := db.Exec("INSERT INTO client_profiles (id, user_id, total_spent) VALUES (?, ?, ?)", uuid.New(), clientID, 200).Error; err != nil {
		t.Fatalf("creating client profile: %v", err)
	}
	platformSettings := models.PlatformSettings{
		Timezone:                     "UTC",
		Currency:                     "EUR",
		EarlyCancellationWindowHours: 24,
		EarlyCancellationFeeAmount:   "50.00",
		LateCancellationWindowHours:  2000,
		LateCancellationFeeAmount:    "70.00",
		WaiveFirstCancellation:       false,
	}
	if err := db.Create(&platformSettings).Error; err != nil {
		t.Fatalf("creating platform settings: %v", err)
	}
	if err := db.Model(&models.PlatformSettings{}).Where("id = ?", platformSettings.ID).Update("waive_first_cancellation", false).Error; err != nil {
		t.Fatalf("disabling first-cancellation waiver for test: %v", err)
	}

	paymentID := uuid.New()
	paymentIntentID := "pi_cancel_test"
	if err := db.Create(&models.Payment{
		ID: paymentID, BookingID: uuid.New(), ClientID: clientID, Amount: 200,
		Status: PaymentStatusHeld, Provider: "stripe", StripePaymentIntentID: &paymentIntentID,
	}).Error; err != nil {
		t.Fatalf("creating payment: %v", err)
	}
	var payment models.Payment
	if err := db.First(&payment, "id = ?", paymentID).Error; err != nil {
		t.Fatalf("loading payment: %v", err)
	}

	scheduledAt := time.Now().UTC().Add(2002 * time.Hour)
	booking := models.Booking{
		ID: uuid.New(), ClientID: clientID, ServiceID: uuid.New(), AddressID: uuid.New(),
		Status: string(dto.BookingStatusConfirmed), ScheduledDate: time.Date(scheduledAt.Year(), scheduledAt.Month(), scheduledAt.Day(), 0, 0, 0, 0, time.UTC),
		ScheduledTime: scheduledAt.Format("15:04"), Frequency: "one_time", BasePrice: 200, TotalPrice: 200, PaymentID: &payment.ID,
	}
	if err := db.Create(&booking).Error; err != nil {
		t.Fatalf("creating booking: %v", err)
	}
	if err := db.Model(&payment).Update("booking_id", booking.ID).Error; err != nil {
		t.Fatalf("linking payment to booking: %v", err)
	}
	refund, err := CancelBooking(clientID, booking.ID, "schedule changed")
	if err != nil {
		t.Fatalf("CancelBooking() error = %v", err)
	}
	if refund.Amount != 130 || refund.FeeDeducted != 70 || refund.Status != "processed" {
		t.Fatalf("refund = (amount %d, fee %d, status %q), want (130, 70, processed)", refund.Amount, refund.FeeDeducted, refund.Status)
	}
	if refund.StripeRefundID == nil || *refund.StripeRefundID != "re_cancel_test" {
		t.Fatalf("Stripe refund id = %#v, want re_cancel_test", refund.StripeRefundID)
	}
	if stripeRequestCount != 1 {
		t.Fatalf("Stripe refund requests = %d, want 1", stripeRequestCount)
	}

	var savedBooking models.Booking
	if err := db.First(&savedBooking, "id = ?", booking.ID).Error; err != nil {
		t.Fatalf("loading cancelled booking: %v", err)
	}
	if savedBooking.Status != string(dto.BookingStatusCancelledWithFee) {
		t.Fatalf("booking status = %q, want %q", savedBooking.Status, string(dto.BookingStatusCancelledWithFee))
	}
	var notifications []models.Notification
	if err := db.Where("user_id = ? AND event_type = ?", clientID, models.EventBookingCancelled).Find(&notifications).Error; err != nil {
		t.Fatalf("loading cancellation notification: %v", err)
	}
	if len(notifications) != 1 || !strings.Contains(notifications[0].Body, "130 EUR") {
		t.Fatalf("cancellation notifications = %#v, want one message with the 130 EUR refund", notifications)
	}

	if _, err := CancelBooking(clientID, booking.ID, "replay"); err == nil {
		t.Fatal("replayed cancellation should be rejected")
	}
	if stripeRequestCount != 1 {
		t.Fatalf("Stripe refund requests after replay = %d, want 1", stripeRequestCount)
	}
}
