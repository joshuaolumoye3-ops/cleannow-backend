package services

import (
	"strings"
	"testing"
	"time"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func TestSubmitRefundAccountDetailsPersistsDetailsAndCreatesChatMessage(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("opening sqlite db: %v", err)
	}
	if err := db.AutoMigrate(&models.Booking{}, &models.Refund{}); err != nil {
		t.Fatalf("migrating models: %v", err)
	}
	if err := db.Exec(`CREATE TABLE chat_messages (
		id CHAR(36) PRIMARY KEY,
		booking_id CHAR(36) NOT NULL,
		sender_id CHAR(36) NOT NULL,
		sender_role TEXT NOT NULL,
		content TEXT,
		message_type VARCHAR(20) NOT NULL DEFAULT 'text',
		is_read BOOLEAN NOT NULL DEFAULT false,
		read_at DATETIME,
		file_url VARCHAR(1000),
		file_name VARCHAR(255),
		file_size INTEGER,
		file_mime_type VARCHAR(120),
		file_public_id VARCHAR(255),
		has_booking_tag BOOLEAN NOT NULL DEFAULT false,
		tag_service_name VARCHAR(255),
		tag_scheduled_date VARCHAR(20),
		tag_scheduled_time VARCHAR(20),
		tag_status VARCHAR(50),
		created_at DATETIME
	)`).Error; err != nil {
		t.Fatalf("creating chat_messages table: %v", err)
	}

	originalDB := database.DB
	database.DB = db
	defer func() { database.DB = originalDB }()

	clientID := uuid.New()
	bookingID := uuid.New()
	refundID := uuid.New()

	booking := models.Booking{ID: bookingID, ClientID: clientID, Status: "CANCELLED_FULL_REFUND"}
	if err := db.Create(&booking).Error; err != nil {
		t.Fatalf("creating booking: %v", err)
	}

	refund := models.Refund{ID: refundID, BookingID: booking.ID, PaymentID: uuid.New(), Amount: 5000, Reason: "admin cancelled", Status: "pending"}
	if err := db.Create(&refund).Error; err != nil {
		t.Fatalf("creating refund: %v", err)
	}

	if err := SubmitRefundAccountDetails(clientID, bookingID, "Account: 12345678\nBank: Test Bank"); err != nil {
		t.Fatalf("SubmitRefundAccountDetails() error = %v", err)
	}

	var saved models.Refund
	if err := db.First(&saved, "id = ?", refundID).Error; err != nil {
		t.Fatalf("fetching refund: %v", err)
	}
	if saved.ClientAccountDetails == "" {
		t.Fatal("expected refund account details to be stored")
	}
	if saved.ClientAccountDetailsSubmittedAt == nil {
		t.Fatal("expected refund submission timestamp to be set")
	}

	var messages []models.ChatMessage
	if err := db.Where("booking_id = ?", bookingID).Find(&messages).Error; err != nil {
		t.Fatalf("fetching chat messages: %v", err)
	}
	if len(messages) != 1 {
		t.Fatalf("expected one chat message, got %d", len(messages))
	}
	if messages[0].Content == "" {
		t.Fatal("expected a chat message to be created")
	}

	if time.Since(*saved.ClientAccountDetailsSubmittedAt) > 2*time.Second {
		t.Fatal("expected submission timestamp to be recent")
	}
}

func TestOverrideBookingStatusCreatesHeldPayoutUntilRefundDetailsAreSubmitted(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("opening sqlite db: %v", err)
	}
	if err := db.AutoMigrate(
		&models.Booking{},
		&models.Refund{},
		&models.Payment{},
		&models.Payout{},
		&models.BookingStatusLog{},
		&models.Notification{},
		&models.NotificationSettings{},
		&models.PlatformSettings{},
		&models.BankDetail{},
	); err != nil {
		t.Fatalf("migrating models: %v", err)
	}
	if err := db.Exec(`CREATE TABLE chat_messages (
		id CHAR(36) PRIMARY KEY,
		booking_id CHAR(36) NOT NULL,
		sender_id CHAR(36) NOT NULL,
		sender_role TEXT NOT NULL,
		content TEXT,
		message_type VARCHAR(20) NOT NULL DEFAULT 'text',
		is_read BOOLEAN NOT NULL DEFAULT false,
		read_at DATETIME,
		file_url VARCHAR(1000),
		file_name VARCHAR(255),
		file_size INTEGER,
		file_mime_type VARCHAR(120),
		file_public_id VARCHAR(255),
		has_booking_tag BOOLEAN NOT NULL DEFAULT false,
		tag_service_name VARCHAR(255),
		tag_scheduled_date VARCHAR(20),
		tag_scheduled_time VARCHAR(20),
		tag_status VARCHAR(50),
		created_at DATETIME
	)`).Error; err != nil {
		t.Fatalf("creating chat_messages table: %v", err)
	}

	originalDB := database.DB
	database.DB = db
	defer func() { database.DB = originalDB }()

	clientID := uuid.New()
	cleanerID := uuid.New()
	bookingID := uuid.New()
	paymentID := uuid.New()

	if err := db.Create(&models.BankDetail{
		ID:            uuid.New(),
		CleanerID:     cleanerID,
		BankName:      "Test Bank",
		AccountName:   "Cleaner Name",
		AccountNumber: "12345678",
	}).Error; err != nil {
		t.Fatalf("creating bank detail: %v", err)
	}

	booking := models.Booking{
		ID:         bookingID,
		ClientID:   clientID,
		CleanerID:  &cleanerID,
		Status:     "CONFIRMED",
		TotalPrice: 10000,
	}
	if err := db.Create(&booking).Error; err != nil {
		t.Fatalf("creating booking: %v", err)
	}

	payment := models.Payment{
		ID:                      paymentID,
		BookingID:               bookingID,
		ClientID:                clientID,
		Amount:                  10000,
		Status:                  PaymentStatusCaptured,
		Provider:                "stripe",
		StripeCheckoutSessionID: nil,
	}
	if err := db.Create(&payment).Error; err != nil {
		t.Fatalf("creating payment: %v", err)
	}

	booking.PaymentID = &paymentID
	if err := db.Save(&booking).Error; err != nil {
		t.Fatalf("updating booking payment id: %v", err)
	}

	adminID := uuid.New()
	if err := OverrideBookingStatus(bookingID.String(), "CANCELLED_FULL_REFUND", "admin cancelled", adminID.String()); err != nil {
		t.Fatalf("OverrideBookingStatus() error = %v", err)
	}

	var messages []models.ChatMessage
	if err := db.Where("booking_id = ?", bookingID).Find(&messages).Error; err != nil {
		t.Fatalf("fetching chat messages: %v", err)
	}
	if len(messages) != 1 {
		t.Fatalf("expected one chat message, got %d", len(messages))
	}
	if messages[0].SenderID != adminID {
		t.Fatalf("expected admin sender id %s, got %s", adminID, messages[0].SenderID)
	}
	if messages[0].SenderRole != "cleaner" {
		t.Fatalf("expected sender_role cleaner, got %s", messages[0].SenderRole)
	}
	if !strings.Contains(messages[0].Content, "cancelled by an admin") {
		t.Fatalf("expected admin cancellation chat content, got %q", messages[0].Content)
	}

	var savedPayment models.Payment
	if err := db.First(&savedPayment, "id = ?", paymentID).Error; err != nil {
		t.Fatalf("fetching payment: %v", err)
	}
	if !savedPayment.HeldForPayout {
		t.Fatal("expected payment to be held for payout")
	}
	if savedPayment.PayoutID == nil {
		t.Fatal("expected payment to reference a payout id")
	}
	if savedPayment.PayoutHoldReason == nil || *savedPayment.PayoutHoldReason == "" {
		t.Fatal("expected payout hold reason to be stored on payment")
	}

	var refunds []models.Refund
	if err := db.Where("booking_id = ?", bookingID).Find(&refunds).Error; err != nil {
		t.Fatalf("fetching refunds: %v", err)
	}
	if len(refunds) != 1 {
		t.Fatalf("expected a refund to be created, got %d", len(refunds))
	}
	if refunds[0].Status != "pending" {
		t.Fatalf("expected refund status pending, got %s", refunds[0].Status)
	}

	var payouts []models.Payout
	if err := db.Where("cleaner_id = ?", cleanerID).Find(&payouts).Error; err != nil {
		t.Fatalf("fetching payouts: %v", err)
	}
	if len(payouts) != 1 {
		t.Fatalf("expected a held payout to be created, got %d", len(payouts))
	}
	if payouts[0].Status != "held" {
		t.Fatalf("expected payout status held, got %s", payouts[0].Status)
	}
	if payouts[0].HoldReason == nil || *payouts[0].HoldReason == "" {
		t.Fatal("expected a hold reason on the payout")
	}

	if err := SubmitRefundAccountDetails(clientID, bookingID, "Account: 12345678\nBank: Test Bank"); err != nil {
		t.Fatalf("SubmitRefundAccountDetails() error = %v", err)
	}

	if err := db.First(&payouts[0], "id = ?", payouts[0].ID).Error; err != nil {
		t.Fatalf("reloading payout: %v", err)
	}
	if payouts[0].Status != "pending" {
		t.Fatalf("expected payout status pending after refund details submission, got %s", payouts[0].Status)
	}
	if payouts[0].HoldReason != nil {
		t.Fatalf("expected hold reason to be cleared, got %v", payouts[0].HoldReason)
	}
}

func TestOverrideBookingStatusCreatesHeldPayoutWhenPaymentIsNotCaptured(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("opening sqlite db: %v", err)
	}
	if err := db.AutoMigrate(
		&models.Booking{},
		&models.Refund{},
		&models.Payment{},
		&models.Payout{},
		&models.BookingStatusLog{},
		&models.Notification{},
		&models.NotificationSettings{},
		&models.PlatformSettings{},
		&models.BankDetail{},
	); err != nil {
		t.Fatalf("migrating models: %v", err)
	}
	if err := db.Exec(`CREATE TABLE chat_messages (
		id CHAR(36) PRIMARY KEY,
		booking_id CHAR(36) NOT NULL,
		sender_id CHAR(36) NOT NULL,
		sender_role TEXT NOT NULL,
		content TEXT,
		message_type VARCHAR(20) NOT NULL DEFAULT 'text',
		is_read BOOLEAN NOT NULL DEFAULT false,
		read_at DATETIME,
		file_url VARCHAR(1000),
		file_name VARCHAR(255),
		file_size INTEGER,
		file_mime_type VARCHAR(120),
		file_public_id VARCHAR(255),
		has_booking_tag BOOLEAN NOT NULL DEFAULT false,
		tag_service_name VARCHAR(255),
		tag_scheduled_date VARCHAR(20),
		tag_scheduled_time VARCHAR(20),
		tag_status VARCHAR(50),
		created_at DATETIME
	)`).Error; err != nil {
		t.Fatalf("creating chat_messages table: %v", err)
	}

	originalDB := database.DB
	database.DB = db
	defer func() { database.DB = originalDB }()

	clientID := uuid.New()
	cleanerID := uuid.New()
	bookingID := uuid.New()
	paymentID := uuid.New()

	if err := db.Create(&models.BankDetail{
		ID:            uuid.New(),
		CleanerID:     cleanerID,
		BankName:      "Test Bank",
		AccountName:   "Cleaner Name",
		AccountNumber: "12345678",
	}).Error; err != nil {
		t.Fatalf("creating bank detail: %v", err)
	}

	booking := models.Booking{
		ID:         bookingID,
		ClientID:   clientID,
		CleanerID:  &cleanerID,
		Status:     "CONFIRMED",
		TotalPrice: 12000,
	}
	if err := db.Create(&booking).Error; err != nil {
		t.Fatalf("creating booking: %v", err)
	}

	payment := models.Payment{
		ID:                      paymentID,
		BookingID:               bookingID,
		ClientID:                clientID,
		Amount:                  12000,
		Status:                  PaymentStatusPending,
		Provider:                "stripe",
		StripeCheckoutSessionID: nil,
	}
	if err := db.Create(&payment).Error; err != nil {
		t.Fatalf("creating payment: %v", err)
	}

	booking.PaymentID = &paymentID
	if err := db.Save(&booking).Error; err != nil {
		t.Fatalf("updating booking payment id: %v", err)
	}

	adminID := uuid.New()
	if err := OverrideBookingStatus(bookingID.String(), "CANCELLED_FULL_REFUND", "admin cancelled", adminID.String()); err != nil {
		t.Fatalf("OverrideBookingStatus() error = %v", err)
	}

	var payouts []models.Payout
	if err := db.Where("cleaner_id = ?", cleanerID).Find(&payouts).Error; err != nil {
		t.Fatalf("fetching payouts: %v", err)
	}
	if len(payouts) != 1 {
		t.Fatalf("expected a held payout to be created, got %d", len(payouts))
	}
	if payouts[0].Status != "held" {
		t.Fatalf("expected payout status held, got %s", payouts[0].Status)
	}
	if payouts[0].Amount != 12000 {
		t.Fatalf("expected payout amount 12000, got %d", payouts[0].Amount)
	}
}
