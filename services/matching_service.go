package services

import (
	"fmt"
	"log"
	"math"
	"sort"
	"time"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// NOTE: This file replaces the TriggerMatchingEngine stub from Module 5.

type candidate struct {
	CleanerID  uuid.UUID
	Score      float64
	DistanceKm float64
}

func fetchCleanerServiceMap(serviceID uuid.UUID) (map[uuid.UUID]bool, error) {
	var assignments []models.CleanerService
	if err := database.DB.Where("service_id = ?", serviceID).Find(&assignments).Error; err != nil {
		return nil, err
	}
	cleanerMap := make(map[uuid.UUID]bool, len(assignments))
	for _, assignment := range assignments {
		cleanerMap[assignment.CleanerID] = true
	}
	return cleanerMap, nil
}

// TriggerMatchingEngineByID is a convenience wrapper used by controllers.
func TriggerMatchingEngineByID(bookingID string) (int, error) {
	id, err := uuid.Parse(bookingID)
	if err != nil {
		return 0, err
	}
	return TriggerMatchingEngine(id)
}

// TriggerMatchingEngine finds suitable cleaners, creates booking_notifications, and notifies them.
func TriggerMatchingEngine(bookingID uuid.UUID) (int, error) {
	var booking models.Booking
	if err := database.DB.Preload("BookingExtras").First(&booking, "id = ?", bookingID).Error; err != nil {
		return 0, err
	}

	// Only run for bookings in PAYMENT_HELD or MATCHING state
	if booking.Status != string(dto.BookingStatusPaymentHeld) && booking.Status != string(dto.BookingStatusMatching) {
		return 0, fmt.Errorf("booking not in matching-eligible state")
	}

	// Load booking address for location
	var address models.Address
	if err := database.DB.First(&address, "id = ?", booking.AddressID).Error; err != nil {
		return 0, err
	}

	serviceCleanerMap, err := fetchCleanerServiceMap(booking.ServiceID)
	if err != nil {
		return 0, err
	}
	serviceFilterEnabled := len(serviceCleanerMap) > 0

	var cleaners []models.CleanerProfile
	if err := database.DB.Where("status = ? AND is_active = ?", "approved", true).Find(&cleaners).Error; err != nil {
		return 0, err
	}

	candidates := make([]candidate, 0)
	scheduledAt, err := combineScheduledDateTime(booking.ScheduledDate, booking.ScheduledTime)
	if err != nil {
		return 0, err
	}
	dow := int(scheduledAt.Weekday())
	bTime, err := time.Parse("15:04", booking.ScheduledTime)
	if err != nil {
		return 0, err
	}

	for _, cp := range cleaners {
		if serviceFilterEnabled {
			if !serviceCleanerMap[cp.UserID] {
				continue
			}
		}

		dist := utils.HaversineDistance(cp.BaseLat, cp.BaseLng, address.Lat, address.Lng)
		if dist > cp.WorkRadiusKM {
			continue
		}

		var avail models.CleanerAvailability
		if err := database.DB.Where("cleaner_id = ? AND day_of_week = ? AND is_active = ?", cp.UserID, dow, true).First(&avail).Error; err != nil {
			continue
		}

		parsedStart, err := time.Parse("15:04", avail.StartTime)
		if err != nil {
			continue
		}
		parsedEnd, err := time.Parse("15:04", avail.EndTime)
		if err != nil {
			continue
		}
		if !(bTime.Equal(parsedStart) || (bTime.After(parsedStart) && bTime.Before(parsedEnd))) {
			continue
		}

		var existing int64
		database.DB.Model(&models.BookingNotification{}).Where("booking_id = ? AND cleaner_id = ?", booking.ID, cp.UserID).Count(&existing)
		if existing > 0 {
			continue
		}

		ratingScore := (cp.AverageRating / 5.0) * 40.0
		if cp.AverageRating == 0 {
			ratingScore = 12.0
		}
		distanceScore := 0.0
		if cp.WorkRadiusKM > 0 {
			distanceScore = math.Max(0, (1.0-(dist/cp.WorkRadiusKM))) * 25.0
		}
		jobsScore := float64(cp.TotalJobsCompleted)
		if jobsScore > 100 {
			jobsScore = 100
		}
		jobsScoreNorm := (jobsScore / 100.0) * 20.0
		responseRateScore := math.Min(cp.ResponseRate, 1.0) * 15.0
		total := ratingScore + distanceScore + jobsScoreNorm + responseRateScore
		if dist <= 2.0 {
			total += 5.0
		}

		candidates = append(candidates, candidate{CleanerID: cp.UserID, Score: total, DistanceKm: dist})
	}

	if len(candidates) == 0 {
		if err := TransitionBookingStatus(database.DB, &booking, string(dto.BookingStatusMatching), "no eligible cleaners found; keeping booking active for retry", "system"); err != nil {
			return 0, err
		}
		log.Printf("[matching] keeping booking=%s active for later matching: no cleaners", booking.ID)
		return 0, nil
	}

	sort.Slice(candidates, func(i, j int) bool { return candidates[i].Score > candidates[j].Score })

	selected := candidates

	notifiedCount := 0
	now := time.Now()
	expires := now.Add(getBookingNotificationTTL())
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		for _, cand := range selected {
			bn := &models.BookingNotification{
				BookingID: booking.ID,
				CleanerID: cand.CleanerID,
				Status:    "sent",
				SentAt:    now,
				ExpiresAt: expires,
			}
			if err := tx.Create(bn).Error; err != nil {
				return err
			}
			log.Printf("[matching] booking notification created for cleaner=%s booking=%s score=%.2f distance=%.2fkm", cand.CleanerID, booking.ID, cand.Score, cand.DistanceKm)
			notifiedCount++
		}

		if booking.Status == string(dto.BookingStatusPaymentHeld) || booking.Status == string(dto.BookingStatusMatching) {
			if err := TransitionBookingStatus(tx, &booking, string(dto.BookingStatusNotified), "notified batch sent", "system"); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}

	log.Printf("[matching] found %d eligible cleaners, notified %d for booking=%s", len(candidates), notifiedCount, booking.ID)

	for _, cand := range selected {
		if err := DispatchNotification(DispatchParams{
			UserID:    cand.CleanerID.String(),
			EventType: models.EventJobSuggestionReceived,
			Title:     "New job suggestion",
			Body:      fmt.Sprintf("A new cleaning job is available for %s at %s.", booking.ScheduledDate, booking.ScheduledTime),
			Data: map[string]interface{}{
				"booking_id":     booking.ID.String(),
				"scheduled_date": booking.ScheduledDate,
				"scheduled_time": booking.ScheduledTime,
			},
		}, database.DB); err != nil {
			log.Printf("[matching] failed to dispatch notification to cleaner=%s booking=%s: %v", cand.CleanerID, booking.ID, err)
		}
	}

	return notifiedCount, nil
}

// SweepExpiredNotifications expires sent notifications and re-runs matching when appropriate.
func SweepExpiredNotifications() (map[string]int, error) {
	now := time.Now()
	var expired []models.BookingNotification
	if err := database.DB.Where("status = ? AND expires_at < ?", "sent", now).Find(&expired).Error; err != nil {
		return nil, err
	}

	expiredCount := 0
	reTriggers := 0
	escalations := 0

	for _, bn := range expired {
		err := database.DB.Transaction(func(tx *gorm.DB) error {
			if err := tx.Model(&bn).Updates(map[string]interface{}{"status": "expired", "responded_at": now}).Error; err != nil {
				return err
			}

			// check remaining sent notifications for this booking
			var remain int64
			tx.Model(&models.BookingNotification{}).Where("booking_id = ? AND status = ?", bn.BookingID, "sent").Count(&remain)
			if remain > 0 {
				return nil
			}

			// check for accepted
			var accepted int64
			tx.Model(&models.BookingNotification{}).Where("booking_id = ? AND status = ?", bn.BookingID, "accepted").Count(&accepted)
			if accepted > 0 {
				return nil
			}

			// re-run matching
			cnt, err := TriggerMatchingEngine(bn.BookingID)
			if err != nil {
				return err
			}
			if cnt == 0 {
				// escalate
				var booking models.Booking
				if err := tx.First(&booking, "id = ?", bn.BookingID).Error; err == nil {
					if err := TransitionBookingStatus(tx, &booking, string(dto.BookingStatusUnassignedAdminEsc), "no eligible cleaners after sweep", "system"); err != nil {
						return err
					}
					escalations++
				}
			} else {
				reTriggers++
			}
			return nil
		})
		if err != nil {
			log.Printf("sweep error for notification %s: %v", bn.ID, err)
			continue
		}
		expiredCount++
	}

	summary := map[string]int{
		"expired_notifications": expiredCount,
		"retriggered_bookings":  reTriggers,
		"escalated_bookings":    escalations,
	}
	return summary, nil
}

// ClaimBooking attempts to atomically assign a booking to a cleaner.
func getMatchingBatchSize() int {
	settings, err := FetchOrCreatePlatformSettings(nil)
	if err != nil {
		log.Printf("[matching] failed to load platform settings: %v", err)
		return 5
	}
	if settings.MatchingBatchSize < 1 {
		return 5
	}
	return settings.MatchingBatchSize
}

func getBookingNotificationTTL() time.Duration {
	settings, err := FetchOrCreatePlatformSettings(nil)
	if err != nil {
		log.Printf("[matching] failed to load platform settings: %v", err)
		return 10 * time.Minute
	}
	if settings.BookingNotificationTTLMinutes < 1 {
		return 10 * time.Minute
	}
	return time.Duration(settings.BookingNotificationTTLMinutes) * time.Minute
}

func ClaimBooking(bookingID, cleanerID string) (bool, error) {
	bID, err := uuid.Parse(bookingID)
	if err != nil {
		return false, err
	}
	cID, err := uuid.Parse(cleanerID)
	if err != nil {
		return false, err
	}

	var success bool
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		var booking models.Booking
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&booking, "id = ?", bID).Error; err != nil {
			return err
		}
		if booking.Status != string(dto.BookingStatusNotified) {
			// someone else claimed it or status changed
			success = false
			return nil
		}

		// set cleaner_id and transition
		booking.CleanerID = &cID
		if err := tx.Save(&booking).Error; err != nil {
			return err
		}
		if err := TransitionBookingStatus(tx, &booking, string(dto.BookingStatusConfirmed), "cleaner accepted", "cleaner"); err != nil {
			return err
		}

		// mark this notification accepted and others superseded
		if err := tx.Model(&models.BookingNotification{}).Where("booking_id = ? AND cleaner_id = ?", bID, cID).
			Updates(map[string]interface{}{"status": "accepted", "responded_at": time.Now()}).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.BookingNotification{}).Where("booking_id = ? AND cleaner_id <> ? AND status = ?", bID, cID, "sent").
			Updates(map[string]interface{}{"status": "expired_superseded", "responded_at": time.Now()}).Error; err != nil {
			return err
		}

		success = true
		return nil
	})
	return success, err
}
