package services

import (
	"errors"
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

const defaultAutoFundSweepInterval = 15 * time.Minute

// autoFundInFlightStatuses are booking states where an occurrence already
// exists and is either awaiting payment or actively being worked — the
// scheduler must never touch these, only ever generate/charge the *next*
// occurrence once the current one reaches a terminal state.
var autoFundInFlightStatuses = map[string]bool{
	string(dto.BookingStatusPaymentHeld):        true,
	string(dto.BookingStatusMatching):           true,
	string(dto.BookingStatusConfirmed):          true,
	string(dto.BookingStatusOnTheWay):           true,
	string(dto.BookingStatusInProgress):         true,
	string(dto.BookingStatusReviewing):          true,
	string(dto.BookingStatusNotified):           true,
	string(dto.BookingStatusUnassignedAdminEsc): true,
	string(dto.BookingStatusDisputed):           true,
}

// StartRecurringAutoFundScheduler launches the background cron that
// automatically charges a client's saved card ahead of each occurrence of
// a recurring series they've opted into auto-funding for. Entirely
// per-series opt-in (RecurringSeries.AutoFundEnabled) — a series with it
// off is completely untouched here and stays on the manual
// OpenNextRecurringOccurrence flow.
func StartRecurringAutoFundScheduler(interval time.Duration) {
	if interval <= 0 {
		interval = defaultAutoFundSweepInterval
	}
	go func() {
		for {
			runRecurringAutoFundTick()
			time.Sleep(interval)
		}
	}()
	log.Printf("[recurring_autofund] started, interval=%s", interval)
}

func runRecurringAutoFundTick() {
	if err := processDueAutoFundBookings(); err != nil {
		log.Printf("[recurring_autofund] failed to process due bookings: %v", err)
	}

	var seriesList []models.RecurringSeries
	if err := database.DB.
		Where("status = ? AND auto_fund_enabled = ?", models.RecurringSeriesStatusActive, true).
		Find(&seriesList).Error; err != nil {
		log.Printf("[recurring_autofund] failed to query active series: %v", err)
		return
	}

	for _, series := range seriesList {
		if err := processAutoFundSeries(series); err != nil {
			log.Printf("[recurring_autofund] series %s: %v", series.ID, err)
		}
	}
}

func processDueAutoFundBookings() error {
	settings, err := GetPlatformSettings()
	if err != nil {
		return fmt.Errorf("loading platform settings: %w", err)
	}
	loc := businessLocationFor(settings)
	now := time.Now().In(loc)

	var bookings []models.Booking
	statusSet := []string{
		string(dto.BookingStatusDraft),
		string(dto.BookingStatusPendingPayment),
		string(dto.BookingStatusPaymentFailed),
	}
	if err := database.DB.Table("bookings").
		Select("bookings.*").
		Joins("JOIN recurring_series ON recurring_series.id = bookings.recurring_series_id").
		Where("bookings.auto_fund_enabled = ? AND recurring_series.status = ? AND bookings.status IN ? AND bookings.frequency IN ?", true, models.RecurringSeriesStatusActive, statusSet, []string{"weekly", "biweekly", "bi_weekly", "monthly"}).
		Scan(&bookings).Error; err != nil {
		return fmt.Errorf("querying due auto-fund bookings: %w", err)
	}

	for _, booking := range bookings {
		scheduledAt := combineDateTime(booking.ScheduledDate, booking.ScheduledTime, loc)
		if !bookingAutoFundDue(booking, scheduledAt, now) {
			continue
		}
		if err := attemptAutoChargeForBooking(booking, loc); err != nil {
			log.Printf("[recurring_autofund] booking %s: %v", booking.ID, err)
		}
	}
	return nil
}

func bookingAutoFundDue(booking models.Booking, scheduledAt time.Time, now time.Time) bool {
	if !booking.AutoFundEnabled {
		return false
	}
	leadHours := booking.AutoFundLeadHours
	if leadHours <= 0 {
		leadHours = 24
	}
	return !now.Before(scheduledAt.Add(-time.Duration(leadHours) * time.Hour))
}

func attemptAutoChargeForBooking(booking models.Booking, loc *time.Location) error {
	scheduledAt := combineDateTime(booking.ScheduledDate, booking.ScheduledTime, loc)
	now := time.Now().In(loc)
	if !bookingAutoFundDue(booking, scheduledAt, now) {
		return nil
	}

	if booking.RecurringSeriesID != nil {
		var series models.RecurringSeries
		if err := database.DB.First(&series, "id = ?", *booking.RecurringSeriesID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		if series.Status != models.RecurringSeriesStatusActive {
			return nil
		}
	}

	if booking.Status == string(dto.BookingStatusPaymentHeld) || booking.Status == string(dto.BookingStatusMatching) ||
		booking.Status == string(dto.BookingStatusConfirmed) || booking.Status == string(dto.BookingStatusOnTheWay) ||
		booking.Status == string(dto.BookingStatusInProgress) || booking.Status == string(dto.BookingStatusCompleted) ||
		booking.Status == string(dto.BookingStatusReviewing) || booking.Status == string(dto.BookingStatusReviewed) ||
		booking.Status == string(dto.BookingStatusCancelledFullRefund) || booking.Status == string(dto.BookingStatusCancelledWithFee) ||
		booking.Status == string(dto.BookingStatusBookingExpired) {
		return nil
	}

	resp, err := InitiatePaymentForBooking(booking.ClientID, booking.ID)
	if err != nil {
		if now.After(scheduledAt) {
			_ = expireBooking(booking.ID)
		}
		return err
	}
	if resp == nil {
		return nil
	}
	if !resp.Charged && resp.CheckoutURL != nil {
		// This booking remains unpaid until the client completes the Stripe
		// Checkout flow. The scheduler should not place the booking into a
		// paid state; it simply leaves it in the payable state and returns.
		return nil
	}
	if now.After(scheduledAt) && resp.Charged {
		return nil
	}
	return nil
}

func processAutoFundSeries(series models.RecurringSeries) error {
	settings, err := GetPlatformSettings()
	if err != nil {
		return fmt.Errorf("loading platform settings: %w", err)
	}
	loc := businessLocationFor(settings)

	var lastBooking models.Booking
	err = database.DB.Where("recurring_series_id = ?", series.ID).
		Order("scheduled_date desc, scheduled_time desc").
		First(&lastBooking).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	hasLastBooking := err == nil
	if hasLastBooking {
		if autoFundInFlightStatuses[lastBooking.Status] {
			// A previous occurrence is still open/in-progress — nothing to
			// generate or charge yet.
			return nil
		}
		if lastBooking.Status == string(dto.BookingStatusDraft) || lastBooking.Status == string(dto.BookingStatusPendingPayment) {
			// An occurrence already exists unpaid — attempt to charge THAT
			// one rather than generating a duplicate.
			return attemptAutoCharge(series, lastBooking, loc)
		}
		// Anything else (COMPLETED, REVIEWED, CANCELLED_*, BOOKING_EXPIRED)
		// means the previous occurrence is done — fall through to generate
		// the next one below.
	}

	nextScheduledAt := combineDateTime(series.NextGenerationDate, series.PreferredTime, loc)
	leadWindow := time.Duration(series.AutoFundLeadHours) * time.Hour
	now := time.Now().In(loc)

	if now.Before(nextScheduledAt.Add(-leadWindow)) {
		// Too early — the lead window for this occurrence hasn't opened yet.
		return nil
	}

	if err := GenerateNextBooking(series.ID.String(), nil); err != nil {
		return err
	}

	var newBooking models.Booking
	if err := database.DB.Where("recurring_series_id = ?", series.ID).
		Order("scheduled_date desc, scheduled_time desc").
		First(&newBooking).Error; err != nil {
		return err
	}

	return attemptAutoCharge(series, newBooking, loc)
}

func attemptAutoCharge(series models.RecurringSeries, booking models.Booking, loc *time.Location) error {
	scheduledAt := combineDateTime(booking.ScheduledDate, booking.ScheduledTime, loc)
	leadWindow := time.Duration(series.AutoFundLeadHours) * time.Hour
	now := time.Now().In(loc)

	if now.Before(scheduledAt.Add(-leadWindow)) {
		return nil
	}

	resp, err := InitiatePaymentForBooking(series.ClientID, booking.ID)
	if err != nil || resp == nil || !resp.Charged {
		// Charge failed (declined card, no saved payment method, etc).
		// InitiatePaymentForBooking already falls back to a hosted
		// Checkout Session the client can complete manually from the app —
		// we only need to let them know it needs their attention. Never
		// assign a cleaner or treat this booking as funded.
		notifyClientAutoFundFailed(series, booking, err)

		if now.After(scheduledAt) {
			// The scheduled time has already passed with no successful
			// funding — don't let it linger indefinitely; the expiry
			// sweeper would eventually catch it anyway, but expiring it
			// now gives the client an immediate, clear signal instead of
			// a stale "pending payment" booking sitting for up to
			// expiry_time_minutes.
			_ = expireBooking(booking.ID)
		}
		return nil
	}

	// Charged successfully. Matching for the general cleaner pool is
	// already triggered asynchronously inside InitiatePaymentForBooking —
	// if this series has a preferred cleaner (one who completed a prior
	// occurrence), try to hand it straight to them instead, skipping the
	// open matching pool entirely.
	if series.PreferredCleanerID != nil {
		if err := assignPreferredCleaner(booking.ID, *series.PreferredCleanerID); err != nil {
			log.Printf("[recurring_autofund] preferred cleaner assign failed for booking %s: %v", booking.ID, err)
		}
	}

	notifyClientAutoFundSucceeded(series, booking)
	return nil
}

// assignPreferredCleaner hands a freshly-funded recurring occurrence
// directly to the cleaner who completed a prior occurrence of the same
// series, bypassing the open matching pool — provided they're still an
// active cleaner. Silently does nothing (falls back to normal matching,
// already in motion from InitiatePaymentForBooking) if they're no longer
// eligible or the booking was already claimed by the time this runs.
func assignPreferredCleaner(bookingID, cleanerID uuid.UUID) error {
	var cleaner models.User
	if err := database.DB.Select("id", "is_active", "role").First(&cleaner, "id = ?", cleanerID).Error; err != nil {
		return nil // preferred cleaner no longer exists — fall back to matching
	}
	if !cleaner.IsActive || cleaner.Role != models.RoleCleaner {
		return nil
	}

	return database.DB.Transaction(func(tx *gorm.DB) error {
		var booking models.Booking
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&booking, "id = ?", bookingID).Error; err != nil {
			return err
		}
		if booking.CleanerID != nil {
			// Already claimed (e.g. by the open matching pool winning the
			// race) — leave it as-is.
			return nil
		}
		if booking.Status != string(dto.BookingStatusMatching) {
			return nil
		}

		cID := cleanerID
		booking.CleanerID = &cID
		if err := tx.Save(&booking).Error; err != nil {
			return err
		}
		return TransitionBookingStatus(tx, &booking, string(dto.BookingStatusConfirmed), "auto-assigned to preferred cleaner from recurring series", "system")
	})
}

func notifyClientAutoFundSucceeded(series models.RecurringSeries, booking models.Booking) {
	_ = DispatchNotification(DispatchParams{
		UserID:    series.ClientID.String(),
		EventType: models.EventAdminMessage,
		Title:     "Your cleaning is booked",
		Body:      "We've charged your saved card for your upcoming cleaning. You're all set — no action needed.",
		Data: map[string]interface{}{
			"booking_id":          booking.ID,
			"recurring_series_id": series.ID,
		},
	}, nil)
}

func notifyClientAutoFundFailed(series models.RecurringSeries, booking models.Booking, chargeErr error) {
	reason := "we couldn't charge your saved card"
	if chargeErr != nil {
		reason = chargeErr.Error()
	}
	_ = DispatchNotification(DispatchParams{
		UserID:    series.ClientID.String(),
		EventType: models.EventAdminMessage,
		Title:     "Action needed: upcoming cleaning unpaid",
		Body:      "We couldn't automatically charge your card for your upcoming cleaning. Please open the app to complete payment, or it may be cancelled.",
		Data: map[string]interface{}{
			"booking_id":          booking.ID,
			"recurring_series_id": series.ID,
			"reason":              reason,
		},
	}, nil)
}

func combineDateTime(date time.Time, hhmm string, loc *time.Location) time.Time {
	t, err := time.Parse("15:04", hhmm)
	if err != nil {
		return date
	}
	return time.Date(date.Year(), date.Month(), date.Day(), t.Hour(), t.Minute(), 0, 0, loc)
}
