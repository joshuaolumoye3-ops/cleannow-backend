package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	// GenerateAheadCount: how many upcoming occurrences a recurring series
	// keeps generated/in-flight at once. Deliberately 1 — each occurrence
	// is only created (and charged) one at a time, either by the client
	// explicitly opening/paying for the next one (OpenNextRecurringOccurrence)
	// or automatically ahead of its scheduled time (see
	// recurring_autofund_scheduler.go) — never pre-billing several weeks
	// in advance.
	GenerateAheadCount = 1
)

type recurringExtraSnapshot struct {
	ServiceExtraID uuid.UUID `json:"service_extra_id"`
	Quantity       int       `json:"quantity"`
}

// OpenNextRecurringOccurrence lets a client explicitly open (and pay for)
// the next occurrence of a weekly/monthly recurring series, once the
// current occurrence has finished. Per product decision, only weekly/
// monthly series work this way — the client drives each occurrence
// one at a time rather than the whole series being pre-billed — one_time
// bookings never call this at all (they have no series).
//
// Guards against double-booking/double-charging:
//   - The series must belong to this client and be "active".
//   - The most recent generated booking in the series must already be in a
//     terminal completed state (COMPLETED/REVIEWED) — you can't open next
//     week's job while this week's is still open, unpaid, or in progress.
//   - If a next occurrence was already opened (e.g. a retried request),
//     this returns that existing one instead of creating a duplicate.
//
// Once payment succeeds, the existing Stripe webhook path
// (payment_webhook_service.go / stripe_payment_service.go) automatically
// calls TriggerMatchingEngineByID exactly as it does for any other paid
// booking — so cleaners are notified the same way a first-time booking
// notifies them, with no special-casing needed here.
func OpenNextRecurringOccurrence(clientID, seriesID uuid.UUID) (*dto.CreateBookingResponse, error) {
	var series models.RecurringSeries
	if err := database.DB.First(&series, "id = ? AND client_id = ?", seriesID, clientID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("recurring series not found")
		}
		return nil, err
	}
	if series.Status != models.RecurringSeriesStatusActive {
		return nil, errors.New("this recurring series is not active")
	}

	var lastBooking models.Booking
	err := database.DB.Where("recurring_series_id = ?", series.ID).
		Order("scheduled_date desc, scheduled_time desc").
		First(&lastBooking).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	if err == nil {
		switch lastBooking.Status {
		case string(dto.BookingStatusCompleted), string(dto.BookingStatusReviewed):
			// current occurrence is done — safe to open the next one.
		case string(dto.BookingStatusDraft), string(dto.BookingStatusPendingPayment):
			// A next occurrence already exists and just hasn't been paid
			// yet — return it instead of generating a second one.
			paymentResp, err := InitiatePaymentForBooking(clientID, lastBooking.ID)
			if err != nil {
				return nil, fmt.Errorf("initiating payment: %w", err)
			}
			return buildCreateBookingResponse(clientID, lastBooking.ID, paymentResp)
		case string(dto.BookingStatusCancelledFullRefund), string(dto.BookingStatusCancelledWithFee), string(dto.BookingStatusBookingExpired):
			// the most recent occurrence fell through — still fine to open
			// a fresh one.
		default:
			return nil, errors.New("the current occurrence must be completed before opening the next one")
		}
	}

	if err := GenerateNextBooking(series.ID.String(), nil); err != nil {
		return nil, fmt.Errorf("opening next occurrence: %w", err)
	}

	var nextBooking models.Booking
	if err := database.DB.Where("recurring_series_id = ?", series.ID).
		Order("scheduled_date desc, scheduled_time desc").
		First(&nextBooking).Error; err != nil {
		return nil, err
	}

	paymentResp, err := InitiatePaymentForBooking(clientID, nextBooking.ID)
	if err != nil {
		return nil, fmt.Errorf("initiating payment: %w", err)
	}
	return buildCreateBookingResponse(clientID, nextBooking.ID, paymentResp)
}

func GenerateUpcomingBookings(seriesID string, count int, db *gorm.DB) error {
	if count <= 0 {
		return nil
	}
	if db == nil {
		db = database.DB
	}

	sID, err := uuid.Parse(seriesID)
	if err != nil {
		return errors.New("invalid series id")
	}

	var series models.RecurringSeries
	if err := db.First(&series, "id = ?", sID).Error; err != nil {
		return err
	}
	if series.Status != models.RecurringSeriesStatusActive {
		return nil
	}

	var snapshots []recurringExtraSnapshot
	snapshotText := strings.TrimSpace(series.ExtrasSnapshot)
	if snapshotText != "" {
		if err := json.Unmarshal([]byte(snapshotText), &snapshots); err != nil {
			return fmt.Errorf("invalid extras snapshot: %w", err)
		}
	}

	service, err := getActiveService(series.ServiceID)
	if err != nil {
		return err
	}

	for i := 0; i < count; i++ {
		bookingExtrasReq := make([]dto.BookingExtraRequest, 0, len(snapshots))
		for _, snap := range snapshots {
			bookingExtrasReq = append(bookingExtrasReq, dto.BookingExtraRequest{
				ServiceExtraID: snap.ServiceExtraID.String(),
				Quantity:       snap.Quantity,
			})
		}

		_, extrasTotal, bookingExtras, err := buildBookingExtras(series.ServiceID, bookingExtrasReq)
		if err != nil {
			return err
		}

		booking := &models.Booking{
			ClientID:          series.ClientID,
			ServiceID:         series.ServiceID,
			AddressID:         series.AddressID,
			RecurringSeriesID: &sID,
			AutoFundEnabled:   series.AutoFundEnabled,
			AutoFundLeadHours: series.AutoFundLeadHours,
			Status:            string(dto.BookingStatusDraft),
			ScheduledDate:     series.NextGenerationDate,
			ScheduledTime:     series.PreferredTime,
			Frequency:         series.Frequency,
			Notes:             nil,
			BasePrice:         service.BasePrice,
			ExtrasTotal:       extrasTotal,
			PromoDiscount:     0,
			TotalPrice:        service.BasePrice + extrasTotal,
		}

		if err := db.Create(booking).Error; err != nil {
			return err
		}

		for i := range bookingExtras {
			bookingExtras[i].BookingID = booking.ID
			if err := db.Create(&bookingExtras[i]).Error; err != nil {
				return err
			}
		}

		if err := TransitionBookingStatus(db, booking, string(dto.BookingStatusDraft), "recurring booking drafted", "system"); err != nil {
			return err
		}

		series.NextGenerationDate = advanceRecurringDate(series.NextGenerationDate, series.Frequency, series.DayOfWeek, series.SecondDayOfWeek)
	}

	if err := db.Model(&series).Update("next_generation_date", series.NextGenerationDate).Error; err != nil {
		return err
	}

	return nil
}

func GenerateNextBooking(seriesID string, db *gorm.DB) error {
	if db == nil {
		db = database.DB
	}

	sID, err := uuid.Parse(seriesID)
	if err != nil {
		return errors.New("invalid series id")
	}

	var series models.RecurringSeries
	if err := db.First(&series, "id = ?", sID).Error; err != nil {
		return err
	}

	if series.Status != models.RecurringSeriesStatusActive {
		return nil
	}

	return GenerateUpcomingBookings(seriesID, 1, db)
}

func PauseSeries(seriesID, clientID string, db *gorm.DB) error {
	if db == nil {
		db = database.DB
	}

	sID, err := uuid.Parse(seriesID)
	if err != nil {
		return errors.New("invalid series id")
	}
	cID, err := uuid.Parse(clientID)
	if err != nil {
		return errors.New("invalid client id")
	}

	var series models.RecurringSeries
	if err := db.First(&series, "id = ? AND client_id = ?", sID, cID).Error; err != nil {
		return err
	}

	if series.Status == models.RecurringSeriesStatusPaused {
		return nil
	}

	if series.Status == models.RecurringSeriesStatusCancelled {
		return errors.New("series already cancelled")
	}

	series.Status = models.RecurringSeriesStatusPaused
	return db.Save(&series).Error
}

func ResumeSeries(seriesID, clientID string, db *gorm.DB) error {
	if db == nil {
		db = database.DB
	}

	sID, err := uuid.Parse(seriesID)
	if err != nil {
		return errors.New("invalid series id")
	}
	cID, err := uuid.Parse(clientID)
	if err != nil {
		return errors.New("invalid client id")
	}

	var series models.RecurringSeries
	if err := db.First(&series, "id = ? AND client_id = ?", sID, cID).Error; err != nil {
		return err
	}

	if series.Status == models.RecurringSeriesStatusActive {
		return nil
	}
	if series.Status == models.RecurringSeriesStatusCancelled {
		return errors.New("series already cancelled")
	}

	if err := db.Model(&series).Update("status", models.RecurringSeriesStatusActive).Error; err != nil {
		return err
	}

	var upcomingCount int64
	err = db.Model(&models.Booking{}).
		Where("recurring_series_id = ? AND status NOT IN ?", sID, []string{string(dto.BookingStatusCompleted), string(dto.BookingStatusReviewed), string(dto.BookingStatusCancelledFullRefund), string(dto.BookingStatusCancelledWithFee)}).
		Count(&upcomingCount).Error
	if err != nil {
		return err
	}

	missing := GenerateAheadCount - int(upcomingCount)
	if missing > 0 {
		return GenerateUpcomingBookings(seriesID, missing, db)
	}

	return nil
}

func EditSchedule(seriesID, clientID string, dayOfWeek *int, preferredTime string, frequency string, db *gorm.DB) error {
	if db == nil {
		db = database.DB
	}

	sID, err := uuid.Parse(seriesID)
	if err != nil {
		return errors.New("invalid series id")
	}
	cID, err := uuid.Parse(clientID)
	if err != nil {
		return errors.New("invalid client id")
	}

	var series models.RecurringSeries
	if err := db.First(&series, "id = ? AND client_id = ?", sID, cID).Error; err != nil {
		return err
	}

	updates := map[string]interface{}{}
	if dayOfWeek != nil {
		updates["day_of_week"] = *dayOfWeek
	}
	if preferredTime != "" {
		updates["preferred_time"] = preferredTime
	}
	if frequency != "" {
		updates["frequency"] = frequency
	}

	if len(updates) == 0 {
		return nil
	}

	if err := db.Model(&series).Updates(updates).Error; err != nil {
		return err
	}

	// Do not touch already-generated bookings; the series rule only applies to future generated bookings.
	if dayOfWeek != nil {
		series.DayOfWeek = *dayOfWeek
	}
	if preferredTime != "" {
		series.PreferredTime = preferredTime
	}
	if frequency != "" {
		series.Frequency = frequency
	}

	series.NextGenerationDate = calculateNextGenerationDate(time.Now(), series.DayOfWeek, series.Frequency)
	return db.Model(&series).Update("next_generation_date", series.NextGenerationDate).Error
}

func CancelSeries(seriesID, clientID string, db *gorm.DB) (map[string]interface{}, error) {
	if db == nil {
		db = database.DB
	}

	sID, err := uuid.Parse(seriesID)
	if err != nil {
		return nil, errors.New("invalid series id")
	}
	cID, err := uuid.Parse(clientID)
	if err != nil {
		return nil, errors.New("invalid client id")
	}

	var series models.RecurringSeries
	if err := db.First(&series, "id = ? AND client_id = ?", sID, cID).Error; err != nil {
		return nil, err
	}

	if series.Status == models.RecurringSeriesStatusCancelled {
		return map[string]interface{}{
			"cancelled_count":     0,
			"total_refund_amount": 0,
			"full_refund_count":   0,
			"fee_deducted_count":  0,
		}, nil
	}

	if err := db.Model(&series).Update("status", models.RecurringSeriesStatusCancelled).Error; err != nil {
		return nil, err
	}

	var bookings []models.Booking
	if err := db.Where("recurring_series_id = ? AND status IN ?", sID, []string{string(dto.BookingStatusPaymentHeld), string(dto.BookingStatusMatching), string(dto.BookingStatusConfirmed)}).
		Find(&bookings).Error; err != nil {
		return nil, err
	}

	cancelledCount := 0
	totalRefundAmount := int64(0)
	fullRefundCount := 0
	feeDeductedCount := 0

	for _, booking := range bookings {
		refund, err := CancelBooking(cID, booking.ID, "Recurring series cancelled")
		if err != nil {
			log.Printf("[recurring] failed to cancel booking %s in series %s: %v", booking.ID, series.ID, err)
			continue
		}
		if refund == nil {
			continue
		}
		cancelledCount++
		totalRefundAmount += refund.Amount
		if refund.FeeDeducted > 0 {
			feeDeductedCount++
		} else {
			fullRefundCount++
		}
	}

	return map[string]interface{}{
		"cancelled_count":     cancelledCount,
		"total_refund_amount": totalRefundAmount,
		"full_refund_count":   fullRefundCount,
		"fee_deducted_count":  feeDeductedCount,
	}, nil
}

func GetRecurringSeries(seriesID, clientID string) (map[string]interface{}, error) {
	if db := database.DB; db != nil {
		if _, err := uuid.Parse(clientID); err != nil {
			return nil, err
		}
	}

	sID, err := uuid.Parse(seriesID)
	if err != nil {
		return nil, errors.New("invalid series id")
	}
	cID, err := uuid.Parse(clientID)
	if err != nil {
		return nil, errors.New("invalid client id")
	}

	var series models.RecurringSeries
	if err := database.DB.First(&series, "id = ? AND client_id = ?", sID, cID).Error; err != nil {
		return nil, err
	}

	upcomingStatuses := []string{
		string(dto.BookingStatusDraft),
		string(dto.BookingStatusPaymentHeld),
		string(dto.BookingStatusMatching),
		string(dto.BookingStatusConfirmed),
		string(dto.BookingStatusOnTheWay),
		string(dto.BookingStatusInProgress),
	}
	pastStatuses := []string{string(dto.BookingStatusCompleted), string(dto.BookingStatusReviewed)}
	cancelledStatuses := []string{string(dto.BookingStatusCancelledFullRefund), string(dto.BookingStatusCancelledWithFee)}

	upcoming, err := queryRecurringBookingSummaries(sID, upcomingStatuses, 0)
	if err != nil {
		return nil, err
	}
	past, err := queryRecurringBookingSummaries(sID, pastStatuses, 10)
	if err != nil {
		return nil, err
	}
	cancelled, err := queryRecurringBookingSummaries(sID, cancelledStatuses, 0)
	if err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"id":                   series.ID.String(),
		"frequency":            series.Frequency,
		"day_of_week":          series.DayOfWeek,
		"second_day_of_week":   series.SecondDayOfWeek,
		"preferred_time":       series.PreferredTime,
		"status":               series.Status,
		"next_generation_date": series.NextGenerationDate.Format("2006-01-02"),
		"auto_fund_enabled":    series.AutoFundEnabled,
		"auto_fund_lead_hours": series.AutoFundLeadHours,
		"upcoming_bookings":    upcoming,
		"past_bookings":        past,
		"cancelled_bookings":   cancelled,
	}, nil
}

// UpdateRecurringAutoFund lets the client turn automatic charging on/off for
// an active series, or change how far ahead of each occurrence it charges.
// Purely a settings change — never touches money itself; the next actual
// charge attempt (recurring_autofund_scheduler.go, or a manual "open next")
// picks up the new setting on its own.
func UpdateRecurringAutoFund(seriesID, clientID uuid.UUID, enabled bool, leadHours int) error {
	if leadHours != 2 && leadHours != 24 {
		leadHours = 24
	}

	result := database.DB.Model(&models.RecurringSeries{}).
		Where("id = ? AND client_id = ?", seriesID, clientID).
		Updates(map[string]interface{}{
			"auto_fund_enabled":    enabled,
			"auto_fund_lead_hours": leadHours,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errors.New("recurring series not found")
	}

	if err := database.DB.Model(&models.Booking{}).
		Where("recurring_series_id = ?", seriesID).
		Updates(map[string]interface{}{
			"auto_fund_enabled":    enabled,
			"auto_fund_lead_hours": leadHours,
		}).Error; err != nil {
		return err
	}
	return nil
}

func queryRecurringBookingSummaries(seriesID uuid.UUID, statuses []string, limit int) ([]map[string]interface{}, error) {
	query := database.DB.Table("bookings").Select(
		"bookings.id, bookings.scheduled_date, bookings.scheduled_time, bookings.status, bookings.total_price, users.full_name as cleaner_name",
	).Joins("LEFT JOIN users ON users.id = bookings.cleaner_id").Where("bookings.recurring_series_id = ?", seriesID)

	if len(statuses) > 0 {
		query = query.Where("bookings.status IN ?", statuses)
	}

	if len(statuses) == 0 || limit == 0 {
		query = query.Order("bookings.scheduled_date asc, bookings.scheduled_time asc")
	} else {
		query = query.Order("bookings.scheduled_date desc, bookings.scheduled_time desc").Limit(limit)
	}

	var rows []struct {
		ID            uuid.UUID
		ScheduledDate time.Time
		ScheduledTime string
		Status        string
		TotalPrice    int64
		CleanerName   *string
	}
	if err := query.Scan(&rows).Error; err != nil {
		return nil, err
	}

	out := make([]map[string]interface{}, 0, len(rows))
	for _, r := range rows {
		cleanerName := ""
		if r.CleanerName != nil {
			cleanerName = *r.CleanerName
		}
		out = append(out, map[string]interface{}{
			"id":             r.ID.String(),
			"scheduled_date": r.ScheduledDate.Format("2006-01-02"),
			"scheduled_time": r.ScheduledTime,
			"status":         r.Status,
			"total_price":    r.TotalPrice,
			"cleaner_name":   cleanerName,
		})
	}

	return out, nil
}

func calculateNextGenerationDate(from time.Time, dayOfWeek int, frequency string) time.Time {
	from = time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, from.Location())
	if frequency == "monthly" {
		return from.AddDate(0, 1, 0)
	}

	target := from
	daysUntil := (dayOfWeek - int(from.Weekday()) + 7) % 7
	target = target.AddDate(0, 0, daysUntil)
	return target
}

// nextDateForDays returns the earliest date strictly after `from` that
// falls on one of the given weekdays (time.Sunday=0 .. time.Saturday=6).
// Used for "twice a week" series, where occurrences alternate between two
// selected days regardless of the series' nominal Frequency.
func nextDateForDays(from time.Time, days []int) time.Time {
	from = time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, from.Location())
	best := from.AddDate(0, 0, 8) // sentinel far enough to always be replaced
	for _, d := range days {
		daysUntil := (d - int(from.Weekday()) + 7) % 7
		if daysUntil == 0 {
			daysUntil = 7 // strictly after `from`, never same day again
		}
		candidate := from.AddDate(0, 0, daysUntil)
		if candidate.Before(best) {
			best = candidate
		}
	}
	return best
}

// advanceRecurringDate computes the next occurrence date after `current`.
// If secondDayOfWeek is non-nil, the series runs twice a week and alternates
// between dayOfWeek/secondDayOfWeek regardless of frequency.
func advanceRecurringDate(current time.Time, frequency string, dayOfWeek int, secondDayOfWeek *int) time.Time {
	if secondDayOfWeek != nil {
		return nextDateForDays(current, []int{dayOfWeek, *secondDayOfWeek})
	}
	if frequency == "weekly" {
		return current.AddDate(0, 0, 7)
	}
	if frequency == "bi_weekly" || frequency == "biweekly" {
		return current.AddDate(0, 0, 14)
	}
	if frequency == "monthly" {
		return current.AddDate(0, 1, 0)
	}
	return current.AddDate(0, 0, 7)
}
