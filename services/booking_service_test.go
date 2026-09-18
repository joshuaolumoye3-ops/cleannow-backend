package services

import (
	"reflect"
	"testing"
	"time"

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
		ID:                 uuid.New(),
		ClientID:           clientID,
		CleanerID:          &cleanerID,
		ServiceID:          serviceID,
		AddressID:          uuid.New(),
		RecurringSeriesID:  &seriesID,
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

func TestEvaluateCancellationUsesEarlyAndLatePolicy(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("opening sqlite db: %v", err)
	}
	if err := db.AutoMigrate(&models.PlatformSettings{}, &models.Booking{}); err != nil {
		t.Fatalf("migrating models: %v", err)
	}
	originalDB := database.DB
	database.DB = db
	defer func() { database.DB = originalDB }()

	settings := models.PlatformSettings{
		EarlyCancellationWindowHours: 24,
		EarlyCancellationFeeAmount:   "10.00",
		LateCancellationWindowHours:  6,
		LateCancellationFeeAmount:    "20.00",
		WaiveFirstCancellation:       false,
	}
	if err := db.Create(&settings).Error; err != nil {
		t.Fatalf("creating settings: %v", err)
	}

	booking := &models.Booking{
		ID:            uuid.New(),
		ClientID:      uuid.New(),
		Status:        string(dto.BookingStatusConfirmed),
		ScheduledDate: time.Now().Add(3 * time.Hour),
		ScheduledTime: "10:00",
		TotalPrice:    10000,
	}

	canCancel, status, refundAmount, feeDeducted, _, err := EvaluateCancellation(booking)
	if err != nil {
		t.Fatalf("EvaluateCancellation() error = %v", err)
	}
	if !canCancel {
		t.Fatal("EvaluateCancellation() should allow cancellation")
	}
	if status != string(dto.BookingStatusCancelledWithFee) {
		t.Fatalf("EvaluateCancellation() status = %q, want %q", status, string(dto.BookingStatusCancelledWithFee))
	}
	if refundAmount != 8000 {
		t.Fatalf("EvaluateCancellation() refundAmount = %d, want 8000", refundAmount)
	}
	if feeDeducted != 2000 {
		t.Fatalf("EvaluateCancellation() feeDeducted = %d, want 2000", feeDeducted)
	}
}

func TestEvaluateCancellationWaivesFirstCancellationFee(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("opening sqlite db: %v", err)
	}
	if err := db.AutoMigrate(&models.PlatformSettings{}, &models.Booking{}); err != nil {
		t.Fatalf("migrating models: %v", err)
	}
	originalDB := database.DB
	database.DB = db
	defer func() { database.DB = originalDB }()

	settings := models.PlatformSettings{
		EarlyCancellationWindowHours: 24,
		EarlyCancellationFeeAmount:   "10.00",
		LateCancellationWindowHours:  6,
		LateCancellationFeeAmount:    "20.00",
		WaiveFirstCancellation:       true,
	}
	if err := db.Create(&settings).Error; err != nil {
		t.Fatalf("creating settings: %v", err)
	}

	booking := &models.Booking{
		ID:            uuid.New(),
		ClientID:      uuid.New(),
		Status:        string(dto.BookingStatusConfirmed),
		ScheduledDate: time.Now().Add(3 * time.Hour),
		ScheduledTime: "10:00",
		TotalPrice:    10000,
	}

	canCancel, status, refundAmount, feeDeducted, _, err := EvaluateCancellation(booking)
	if err != nil {
		t.Fatalf("EvaluateCancellation() error = %v", err)
	}
	if !canCancel {
		t.Fatal("EvaluateCancellation() should allow cancellation")
	}
	if status != string(dto.BookingStatusCancelledFullRefund) {
		t.Fatalf("EvaluateCancellation() status = %q, want %q", status, string(dto.BookingStatusCancelledFullRefund))
	}
	if refundAmount != 10000 {
		t.Fatalf("EvaluateCancellation() refundAmount = %d, want 10000", refundAmount)
	}
	if feeDeducted != 0 {
		t.Fatalf("EvaluateCancellation() feeDeducted = %d, want 0", feeDeducted)
	}
}
