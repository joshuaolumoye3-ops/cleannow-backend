package services

import (
	"testing"
	"time"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func TestSubmitRefundAccountDetailsPersistsDetailsAndCreatesChatMessage(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("opening sqlite db: %v", err)
	}
	if err := db.AutoMigrate(&models.User{}, &models.Booking{}, &models.Refund{}, &models.ChatMessage{}); err != nil {
		t.Fatalf("migrating models: %v", err)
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
