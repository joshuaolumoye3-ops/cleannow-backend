package database

import (
	"log"
	"strings"

	"github.com/cleaners/cleannow-backend/models"
	"gorm.io/gorm"
)

func Migrate() {
	for _, model := range []interface{}{
		&models.User{},
		&models.OTPCode{},
		&models.RefreshToken{},
		&models.Address{},
		&models.ClientProfile{},
		&models.PaymentMethod{},
		&models.Payment{},
		&models.Refund{},
		&models.Review{},
		&models.LegalPage{},
		&models.FAQ{},
		&models.Service{},
		&models.ServiceExtra{},
		&models.Booking{},
		&models.BookingExtra{},
		&models.BookingStatusLog{},
		&models.RecurringSeries{},
		&models.CleanerProfile{},
		&models.CleanerAvailability{},
		&models.BookingNotification{},
		&models.CleanerService{},
		&models.CleanerDocument{},
		&models.BankDetail{},
		&models.CleanerLocation{},
		&models.JobPhoto{},
		&models.JobProgressItem{},
		&models.Dispute{},
		&models.CommissionRule{},
		&models.Notification{},
		&models.NotificationBroadcast{},
		&models.NotificationSettings{},
		&models.PushDevice{},
		&models.PlatformSettings{},
		&models.Payout{},
		&models.ChatMessage{},
	} {
		if err := migrateModelWithDB(DB, model); err != nil {
			log.Fatalf("[migrate] schema migration failed for %T: %v", model, err)
		}
	}
	log.Println("[migrate] schema up to date")
}

func migrateModelWithDB(db *gorm.DB, model interface{}) error {
	if db == nil {
		return nil
	}

	if db.Migrator().HasTable(model) {
		return db.AutoMigrate(model)
	}

	if err := db.AutoMigrate(model); err != nil {
		if isIgnorableMigrationError(err) {
			log.Printf("[migrate] skipped existing table for %T", model)
			return nil
		}
		return err
	}

	return nil
}

func isIgnorableMigrationError(err error) bool {
	if err == nil {
		return false
	}

	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "already exists") ||
		strings.Contains(msg, "error 1050") ||
		strings.Contains(msg, "error 1060") ||
		strings.Contains(msg, "error 1813") ||
		strings.Contains(msg, "duplicate column")
}
