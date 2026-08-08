package services

import (
	"log"
	"time"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const defaultBookingExpirySweepInterval = 1 * time.Minute

// bookingExpiryEligibleStatuses are the pre-payment states a booking can be
// abandoned in. Anything past PAYMENT_HELD has real captured money behind
// it and must go through the cancellation/refund flow instead of a silent
// expiry.
var bookingExpiryEligibleStatuses = []string{
	string(dto.BookingStatusDraft),
	string(dto.BookingStatusPendingPayment),
}

// StartBookingExpirySweeper launches the background cron that enforces
// platform settings' expiry_time_minutes: a booking that's been sitting
// unpaid (DRAFT / PENDING_PAYMENT) longer than that window is moved to
// BOOKING_EXPIRED, exactly like other terminal booking states, so it stops
// showing up as an active/open booking anywhere (client "my bookings",
// admin dashboards, etc). Call once from main() after database.Connect().
func StartBookingExpirySweeper(interval time.Duration) {
	if interval <= 0 {
		interval = defaultBookingExpirySweepInterval
	}
	go func() {
		for {
			runBookingExpirySweepTick()
			time.Sleep(interval)
		}
	}()
	log.Printf("[booking_expiry_sweeper] started, interval=%s", interval)
}

func runBookingExpirySweepTick() {
	settings, err := GetPlatformSettings()
	if err != nil {
		log.Printf("[booking_expiry_sweeper] failed to load platform settings: %v", err)
		return
	}
	if settings.ExpiryTimeMinutes <= 0 {
		// 0/negative means "no expiry enforced" — leave drafts alone.
		return
	}

	cutoff := time.Now().Add(-time.Duration(settings.ExpiryTimeMinutes) * time.Minute)

	var ids []uuid.UUID
	if err := database.DB.Model(&models.Booking{}).
		Where("status IN ? AND created_at <= ?", bookingExpiryEligibleStatuses, cutoff).
		Order("created_at asc").
		Limit(200).
		Pluck("id", &ids).Error; err != nil {
		log.Printf("[booking_expiry_sweeper] failed to query expirable bookings: %v", err)
		return
	}

	for _, id := range ids {
		if err := expireBooking(id); err != nil {
			log.Printf("[booking_expiry_sweeper] failed to expire booking %s: %v", id, err)
		}
	}
}

func expireBooking(bookingID uuid.UUID) error {
	return database.DB.Transaction(func(tx *gorm.DB) error {
		var booking models.Booking
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&booking, "id = ?", bookingID).Error; err != nil {
			return err
		}

		// Re-check inside the lock: another sweep tick, or the client
		// completing payment in the meantime, may have already moved this
		// booking past DRAFT/PENDING_PAYMENT.
		stillEligible := false
		for _, s := range bookingExpiryEligibleStatuses {
			if booking.Status == s {
				stillEligible = true
				break
			}
		}
		if !stillEligible {
			return nil
		}

		return TransitionBookingStatus(tx, &booking, string(dto.BookingStatusBookingExpired), "expired: not paid within expiry_time_minutes", "system")
	})
}
