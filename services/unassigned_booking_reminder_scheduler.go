package services

import (
	"fmt"
	"log"
	"time"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	defaultUnassignedBookingReminderInterval = 15 * time.Minute
	unassignedBookingReminderLeadTime        = 24 * time.Hour
)

var unassignedBookingReminderStatuses = []string{
	string(dto.BookingStatusPaymentHeld),
	string(dto.BookingStatusMatching),
	string(dto.BookingStatusNotified),
	string(dto.BookingStatusUnassignedAdminEsc),
	string(dto.BookingStatusConfirmed),
}

// StartUnassignedBookingReminderScheduler alerts clients once when a paid
// booking is within 24 hours and still has no cleaner assigned.
func StartUnassignedBookingReminderScheduler(interval time.Duration) {
	if interval <= 0 {
		interval = defaultUnassignedBookingReminderInterval
	}
	go func() {
		for {
			runUnassignedBookingReminderTick()
			time.Sleep(interval)
		}
	}()
	log.Printf("[unassigned_booking_reminder] started, interval=%s", interval)
}

func runUnassignedBookingReminderTick() {
	settings, err := GetPlatformSettings()
	if err != nil {
		log.Printf("[unassigned_booking_reminder] failed to load platform settings: %v", err)
		return
	}
	loc := businessLocationFor(settings)
	now := time.Now().In(loc)
	lastDate := now.Add(unassignedBookingReminderLeadTime)

	var bookingIDs []uuid.UUID
	if err := database.DB.Model(&models.Booking{}).
		Where("cleaner_id IS NULL AND status IN ?", unassignedBookingReminderStatuses).
		Where("scheduled_date >= ? AND scheduled_date <= ?", now.Format("2006-01-02"), lastDate.Format("2006-01-02")).
		Order("scheduled_date asc, scheduled_time asc").
		Limit(500).
		Pluck("id", &bookingIDs).Error; err != nil {
		log.Printf("[unassigned_booking_reminder] failed to query bookings: %v", err)
		return
	}

	for _, bookingID := range bookingIDs {
		if err := sendUnassignedBookingReminder(bookingID, now, loc); err != nil {
			log.Printf("[unassigned_booking_reminder] booking=%s failed: %v", bookingID, err)
		}
	}
}

func sendUnassignedBookingReminder(bookingID uuid.UUID, now time.Time, loc *time.Location) error {
	return database.DB.Transaction(func(tx *gorm.DB) error {
		var booking models.Booking
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&booking, "id = ?", bookingID).Error; err != nil {
			return err
		}
		if booking.CleanerID != nil || !containsString(unassignedBookingReminderStatuses, booking.Status) {
			return nil
		}

		due, err := isUnassignedBookingReminderDue(&booking, now, loc)
		if err != nil {
			return err
		}
		if !due {
			return nil
		}

		var prior int64
		if err := tx.Model(&models.Notification{}).
			Where("user_id = ? AND event_type = ? AND data LIKE ?", booking.ClientID, models.EventUnassignedBookingReminder, "%"+booking.ID.String()+"%").
			Count(&prior).Error; err != nil {
			return fmt.Errorf("checking prior reminder: %w", err)
		}
		if prior > 0 {
			return nil
		}

		body := fmt.Sprintf("Your cleaning is scheduled for %s at %s, but no cleaner has been assigned yet. Would you like to move it to a later date? Open the booking and choose Edit date.", booking.ScheduledDate.Format("2006-01-02"), booking.ScheduledTime)
		return DispatchNotification(DispatchParams{
			UserID:    booking.ClientID.String(),
			EventType: models.EventUnassignedBookingReminder,
			Title:     "No cleaner assigned yet",
			Body:      body,
			Data: map[string]interface{}{
				"booking_id": booking.ID.String(),
				"action":     "edit_booking",
				"route":      fmt.Sprintf("/(client)/bookings/modify?id=%s", booking.ID.String()),
			},
		}, tx)
	})
}

func isUnassignedBookingReminderDue(booking *models.Booking, now time.Time, loc *time.Location) (bool, error) {
	if booking.CleanerID != nil || !containsString(unassignedBookingReminderStatuses, booking.Status) {
		return false, nil
	}
	scheduledAt, err := scheduledTimeInLocation(booking.ScheduledDate, booking.ScheduledTime, loc)
	if err != nil {
		return false, err
	}
	return scheduledAt.After(now) && !scheduledAt.After(now.Add(unassignedBookingReminderLeadTime)), nil
}

func containsString(items []string, value string) bool {
	for _, item := range items {
		if item == value {
			return true
		}
	}
	return false
}
