package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"
	_ "time/tzdata" // embeds the IANA timezone database into the binary, so

	// time.LoadLocation below works even on minimal Docker images (e.g.
	// distroless/alpine without the OS tzdata package installed) — without
	// this, LoadLocation silently falls back to UTC on such images, which
	// was the actual root cause of same-day bookings being rejected: the
	// server's raw clock runs UTC while the business operates in
	// Europe/Berlin (UTC+1/+2), so "9am today" was being compared against
	// a UTC "now" 1-2 hours ahead of real local time.

	"github.com/cleaners/cleannow-backend/config"
	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// businessLocationFor resolves the timezone every scheduling decision in
// this file should be made against, from platform_settings.timezone —
// admin-configurable (no code change/redeploy needed to correctly serve a
// different country) rather than hardcoded. Falls back to Europe/Berlin,
// then UTC, if the configured value is empty or invalid, logging a warning
// either way rather than failing the request outright.
func businessLocationFor(settings *models.PlatformSettings) *time.Location {
	tz := "Europe/Berlin"
	if settings != nil && strings.TrimSpace(settings.Timezone) != "" {
		tz = strings.TrimSpace(settings.Timezone)
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		log.Printf("[booking] invalid timezone %q in platform settings, falling back to Europe/Berlin: %v", tz, err)
		loc, err = time.LoadLocation("Europe/Berlin")
		if err != nil {
			log.Printf("[booking] failed to load Europe/Berlin timezone, falling back to UTC: %v", err)
			return time.UTC
		}
	}
	return loc
}

const (
	PaymentStatusPending  = "pending"
	PaymentStatusHeld     = "held"
	PaymentStatusCaptured = "captured"
	PaymentStatusFailed   = "failed"
	PaymentStatusRefunded = "refunded"
)

func normalizeAdminBookingStatus(status string) string {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "PENDING", "PENDING_PAYMENT":
		return string(dto.BookingStatusPendingPayment)
	case "CONFIRMED":
		return string(dto.BookingStatusConfirmed)
	case "COMPLETED":
		return string(dto.BookingStatusCompleted)
	case "CANCELLED", "CANCELLED_FULL_REFUND":
		return string(dto.BookingStatusCancelledFullRefund)
	case "CANCELLED_WITH_FEE":
		return string(dto.BookingStatusCancelledWithFee)
	default:
		return strings.TrimSpace(status)
	}
}

// TransitionBookingStatus updates a booking status and writes a corresponding status log row.
func TransitionBookingStatus(tx *gorm.DB, booking *models.Booking, toStatus string, reason string, actor string) error {
	fromStatus := booking.Status
	if fromStatus == toStatus {
		return nil
	}

	booking.Status = toStatus
	if err := tx.Save(booking).Error; err != nil {
		return fmt.Errorf("updating booking status: %w", err)
	}

	logEntry := &models.BookingStatusLog{
		BookingID: booking.ID,
		Actor:     actor,
		ToStatus:  toStatus,
		Reason:    &reason,
	}
	if fromStatus != "" {
		logEntry.FromStatus = &fromStatus
	}

	if err := tx.Create(logEntry).Error; err != nil {
		return fmt.Errorf("creating booking status log: %w", err)
	}

	return nil
}

func normalizeBookingFrequency(freq string) string {
	return strings.ReplaceAll(strings.TrimSpace(strings.ToLower(freq)), "-", "_")
}

func resolveRecurringDayOfWeek(req dto.CreateBookingRequest, fallback time.Time) int {
	if req.DayOfWeek != nil {
		return *req.DayOfWeek
	}
	return int(fallback.Weekday())
}

func normalizeCustomDateList(items []string) ([]string, error) {
	if len(items) == 0 {
		return nil, errors.New("custom_dates is required for custom bookings")
	}

	seen := make(map[string]struct{}, len(items))
	normalized := make([]string, 0, len(items))
	for _, raw := range items {
		value := strings.TrimSpace(raw)
		if value == "" {
			continue
		}
		date, err := time.Parse("2006-01-02", value)
		if err != nil {
			continue
		}
		key := date.Format("2006-01-02")
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		normalized = append(normalized, key)
	}
	if len(normalized) == 0 {
		return nil, errors.New("custom_dates does not contain any valid dates")
	}
	sort.Strings(normalized)
	return normalized, nil
}

func serializeBookingCustomDates(items []string) string {
	if len(items) == 0 {
		return "[]"
	}
	values, err := normalizeCustomDateList(items)
	if err != nil {
		return "[]"
	}
	payload, err := json.Marshal(values)
	if err != nil {
		return "[]"
	}
	return string(payload)
}

func parseBookingCustomDates(raw string) ([]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	var dates []string
	if err := json.Unmarshal([]byte(trimmed), &dates); err != nil {
		return nil, err
	}
	return normalizeCustomDateList(dates)
}

func parseCustomScheduleDates(req dto.CreateBookingRequest) ([]time.Time, error) {
	items := req.CustomDates
	if len(items) == 0 && strings.TrimSpace(req.ScheduledDate) != "" {
		items = []string{req.ScheduledDate}
	}
	if len(items) == 0 {
		return nil, errors.New("custom_dates is required for custom recurring bookings")
	}

	normalized, err := normalizeCustomDateList(items)
	if err != nil {
		return nil, err
	}
	parsed := make([]time.Time, 0, len(normalized))
	for _, value := range normalized {
		date, err := time.Parse("2006-01-02", value)
		if err != nil {
			return nil, err
		}
		parsed = append(parsed, date)
	}
	return parsed, nil
}

func bookingPrimaryScheduledDate(booking models.Booking) string {
	if strings.EqualFold(booking.Frequency, "custom") {
		if parsed, err := parseBookingCustomDates(booking.CustomDates); err == nil && len(parsed) > 0 {
			return parsed[0]
		}
	}
	return booking.ScheduledDate.Format("2006-01-02")
}

func pickBookingStatus(statuses ...string) string {
	priority := map[string]int{
		"DISPUTED":        90,
		"REVIEWING":       80,
		"IN_PROGRESS":     70,
		"ON_THE_WAY":      60,
		"CONFIRMED":       50,
		"MATCHING":        40,
		"PAYMENT_HELD":    30,
		"NOTIFIED":        25,
		"COMPLETED":       20,
		"REVIEWED":        15,
		"DRAFT":           10,
		"PENDING_PAYMENT": 5,
	}
	bestStatus := ""
	bestScore := -1
	for _, status := range statuses {
		trimmed := strings.TrimSpace(status)
		if trimmed == "" {
			continue
		}
		score := priority[strings.ToUpper(trimmed)]
		if score > bestScore {
			bestStatus = trimmed
			bestScore = score
		}
	}
	return bestStatus
}

func uniqueSortedDates(values []string) []string {
	seen := map[string]struct{}{}
	ordered := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		ordered = append(ordered, value)
	}
	sort.Strings(ordered)
	return ordered
}

func earliestDateFromStrings(values []string) time.Time {
	if len(values) == 0 {
		return time.Time{}
	}
	selected := values[0]
	for _, value := range values[1:] {
		if value < selected {
			selected = value
		}
	}
	parsed, err := time.Parse("2006-01-02", selected)
	if err != nil {
		return time.Time{}
	}
	return parsed
}

func collapseCustomBookingRows(bookings []models.Booking) []models.Booking {
	if len(bookings) == 0 {
		return nil
	}

	result := make([]models.Booking, 0, len(bookings))
	indexByKey := make(map[string]int)
	for _, booking := range bookings {
		if !strings.EqualFold(booking.Frequency, "custom") {
			result = append(result, booking)
			continue
		}

		parsedDates, err := parseBookingCustomDates(booking.CustomDates)
		if err != nil || len(parsedDates) == 0 {
			result = append(result, booking)
			continue
		}

		noteKey := ""
		if booking.Notes != nil {
			noteKey = *booking.Notes
		}
		key := strings.Join([]string{
			booking.ClientID.String(),
			booking.ServiceID.String(),
			booking.AddressID.String(),
			noteKey,
			strings.Join(parsedDates, ","),
		}, "|")
		if idx, ok := indexByKey[key]; ok {
			representative := &result[idx]
			existingDates, _ := parseBookingCustomDates(representative.CustomDates)
			mergedDates := uniqueSortedDates(append(existingDates, parsedDates...))
			representative.CustomDates = serializeBookingCustomDates(mergedDates)
			representative.Status = pickBookingStatus(representative.Status, booking.Status)
			representative.ScheduledDate = earliestDateFromStrings(mergedDates)
			continue
		}

		clone := booking
		clone.CustomDates = serializeBookingCustomDates(parsedDates)
		clone.ScheduledDate = earliestDateFromStrings(parsedDates)
		result = append(result, clone)
		indexByKey[key] = len(result) - 1
	}
	return result
}

// collapseRecurringSeriesRows groups bookings that belong to the same
// recurring series into a single representative booking. The representative
// booking will have `CustomDates` populated with a serialized list of all
// occurrence dates and `ScheduledDate` set to the earliest occurrence.
func collapseRecurringSeriesRows(bookings []models.Booking) []models.Booking {
	if len(bookings) == 0 {
		return nil
	}

	result := make([]models.Booking, 0, len(bookings))
	indexBySeries := make(map[string]int)

	for _, booking := range bookings {
		if booking.RecurringSeriesID == nil {
			result = append(result, booking)
			continue
		}

		key := booking.RecurringSeriesID.String()
		// Use bookingPrimaryScheduledDate to get a canonical date string for
		// both custom and non-custom bookings.
		dateStr := bookingPrimaryScheduledDate(booking)

		if idx, ok := indexBySeries[key]; ok {
			rep := &result[idx]
			// merge dates
			existingDates, _ := parseBookingCustomDates(rep.CustomDates)
			merged := uniqueSortedDates(append(existingDates, dateStr))
			rep.CustomDates = serializeBookingCustomDates(merged)
			rep.Status = pickBookingStatus(rep.Status, booking.Status)
			rep.ScheduledDate = earliestDateFromStrings(merged)
			continue
		}

		clone := booking
		// initialize custom dates array with this booking's date
		clone.CustomDates = serializeBookingCustomDates([]string{dateStr})
		clone.ScheduledDate = earliestDateFromStrings([]string{dateStr})
		result = append(result, clone)
		indexBySeries[key] = len(result) - 1
	}
	return result
}

func normalizeCancellationReason(reason string) string {
	return strings.TrimSpace(reason)
}

func normalizeBookingExtras(extras []dto.BookingExtraRequest) []dto.BookingExtraRequest {
	if len(extras) == 0 {
		return nil
	}

	normalized := make([]dto.BookingExtraRequest, 0, len(extras))
	for _, extra := range extras {
		if extra.Quantity < 1 {
			continue
		}
		normalized = append(normalized, extra)
	}

	if len(normalized) == 0 {
		return nil
	}

	return normalized
}

// validateBookingSchedule enforces the scheduling rules configured in
// platform settings:
//   - allow_same_day: if the requested date is today and this is false,
//     the booking is rejected outright.
//   - min_lead_time_hours: the scheduled date+time must be at least this
//     many hours from now — applies whether or not it's a same-day
//     booking, so a same-day slot 10 minutes from now is still rejected
//     unless min_lead_time_hours is small enough to allow it.
//   - max_advance_days: the scheduled date cannot be further out than this
//     many days from today.
//
// validateBookingSchedule enforces the scheduling rules configured in
// platform settings:
//   - allow_same_day: if the requested date is today and this is false,
//     the booking is rejected outright.
//   - min_lead_time_hours: ONLY applies to same-day bookings — this is an
//     hours-based cutoff for "how soon today can you book" (e.g. business
//     hours 8am-6pm, min_lead_time_hours=7 means a booking requested at
//     3pm today is rejected since only 3 hours remain, but 10am is fine).
//     It has no bearing on tomorrow or any later date — a future date is
//     never subject to an hours-based lead time, only max_advance_days.
//   - max_advance_days: the scheduled date cannot be further out than this
//     many days from today, checked regardless of same-day status.
func resolveBookingAutoFundSettings(req dto.CreateBookingRequest, fallbackLeadHours int) (bool, int) {
	if !req.AutoFundEnabled {
		return false, 0
	}
	if !isRecurringAutoFundEligibleFrequency(req.Frequency) {
		return false, 0
	}

	leadHours := req.AutoFundLeadHours
	if leadHours == 0 {
		if fallbackLeadHours > 0 {
			leadHours = fallbackLeadHours
		} else {
			leadHours = 24
		}
	}

	return true, leadHours
}

func isRecurringAutoFundEligibleFrequency(frequency string) bool {
	switch strings.ToLower(strings.TrimSpace(frequency)) {
	case "weekly", "biweekly", "bi_weekly", "monthly":
		return true
	default:
		return false
	}
}

func validateBookingSchedule(scheduledDate time.Time, scheduledTime string, settings *models.PlatformSettings) error {
	timeOfDay, err := time.Parse("15:04", strings.TrimSpace(scheduledTime))
	if err != nil {
		return errors.New("scheduled_time must be in HH:MM format")
	}

	businessLocation := businessLocationFor(settings)
	now := time.Now().In(businessLocation)
	scheduledAt := time.Date(
		scheduledDate.Year(), scheduledDate.Month(), scheduledDate.Day(),
		timeOfDay.Hour(), timeOfDay.Minute(), 0, 0, businessLocation,
	)

	if scheduledAt.Before(now) {
		return errors.New("scheduled_date/scheduled_time cannot be in the past")
	}

	isSameDay := scheduledDate.Year() == now.Year() && scheduledDate.YearDay() == now.YearDay()

	if isSameDay {
		if !settings.AllowSameDay {
			return errors.New("same-day bookings are not currently available; please choose a later date")
		}
		if settings.MinLeadTimeHours > 0 {
			minAllowed := now.Add(time.Duration(settings.MinLeadTimeHours) * time.Hour)
			if scheduledAt.Before(minAllowed) {
				return fmt.Errorf("same-day bookings must be scheduled at least %d hour(s) from now", settings.MinLeadTimeHours)
			}
		}
	}
	// Any date after today (tomorrow onward) skips the lead-time check
	// entirely — it's only ever gated by max_advance_days below.

	if settings.MaxAdvanceDays > 0 {
		maxAllowedDate := now.AddDate(0, 0, settings.MaxAdvanceDays)
		maxAllowedDate = time.Date(maxAllowedDate.Year(), maxAllowedDate.Month(), maxAllowedDate.Day(), 23, 59, 59, 0, now.Location())
		if scheduledAt.After(maxAllowedDate) {
			return fmt.Errorf("bookings cannot be scheduled more than %d day(s) in advance", settings.MaxAdvanceDays)
		}
	}

	return nil
}

func CreateBooking(clientID uuid.UUID, req dto.CreateBookingRequest) (*dto.CreateBookingResponse, error) {
	req.Frequency = normalizeBookingFrequency(req.Frequency)
	req.Extras = normalizeBookingExtras(req.Extras)

	serviceID, err := uuid.Parse(req.ServiceID)
	if err != nil {
		return nil, errors.New("invalid service id")
	}
	addressID, err := uuid.Parse(req.AddressID)
	if err != nil {
		return nil, errors.New("invalid address id")
	}

	service, err := getActiveService(serviceID)
	if err != nil {
		return nil, err
	}

	if _, err := getClientAddress(clientID, addressID); err != nil {
		return nil, err
	}

	scheduledDate, err := time.Parse("2006-01-02", req.ScheduledDate)
	if err != nil {
		return nil, errors.New("scheduled_date must be in YYYY-MM-DD format")
	}

	settings, err := GetPlatformSettings()
	if err != nil {
		return nil, fmt.Errorf("loading platform settings: %w", err)
	}
	if req.Frequency == "custom" {
		customDates, err := parseCustomScheduleDates(req)
		if err != nil {
			return nil, err
		}
		if len(customDates) == 0 {
			return nil, errors.New("custom_dates is required for custom selection")
		}
		return createCustomBookingSeries(clientID, req, customDates, serviceID, addressID, service, settings)
	}

	if strings.TrimSpace(req.ScheduledTime) == "" {
		return nil, errors.New("scheduled_time is required")
	}
	if err := validateBookingSchedule(scheduledDate, req.ScheduledTime, settings); err != nil {
		return nil, err
	}
	if req.Frequency != "one_time" && !settings.AllowRecurring {
		return nil, errors.New("recurring bookings are not currently available")
	}

	// Express is automatic for eligible same-day bookings. Future bookings
	// cannot opt into it, even if a client tampers with the request payload.
	isSameDay := scheduledDate.Format("2006-01-02") == time.Now().Format("2006-01-02")
	isExpress := isSameDay && settings.ExpressJobSurcharge
	if req.IsExpress && !isSameDay {
		return nil, errors.New("express service is only available for same-day bookings")
	}
	var expressSurcharge int64
	if isExpress {
		if !settings.ExpressJobSurcharge {
			return nil, errors.New("express service is not currently available")
		}
		expressSurcharge = parseSettingsAmount(settings.ExpressJobSurchargeAmount)
	}

	_, extrasTotal, bookingExtras, err := buildBookingExtras(serviceID, req.Extras)
	if err != nil {
		return nil, err
	}

	if req.Frequency != "one_time" {
		snapshots := make([]recurringExtraSnapshot, 0, len(req.Extras))
		for _, extra := range req.Extras {
			extraID, _ := uuid.Parse(extra.ServiceExtraID)
			snapshots = append(snapshots, recurringExtraSnapshot{
				ServiceExtraID: extraID,
				Quantity:       extra.Quantity,
			})
		}

		extrasSnapshot := "[]"
		if len(snapshots) > 0 {
			payload, err := json.Marshal(snapshots)
			if err != nil {
				return nil, err
			}
			extrasSnapshot = string(payload)
		}

		leadHours := req.AutoFundLeadHours
		if leadHours == 0 {
			leadHours = 24
		}

		// Preferred time for the series: prefer explicit preferred_time/start_time
		preferredTimeVal := req.PreferredTime
		if strings.TrimSpace(preferredTimeVal) == "" {
			preferredTimeVal = req.PreferredStartTime
		}
		if strings.TrimSpace(preferredTimeVal) == "" {
			preferredTimeVal = req.ScheduledTime
		}

		series := &models.RecurringSeries{
			ClientID:           clientID,
			ServiceID:          serviceID,
			AddressID:          addressID,
			Frequency:          req.Frequency,
			DayOfWeek:          resolveRecurringDayOfWeek(req, scheduledDate),
			SecondDayOfWeek:    req.SecondDayOfWeek,
			PreferredTime:      preferredTimeVal,
			ExtrasSnapshot:     extrasSnapshot,
			Status:             models.RecurringSeriesStatusActive,
			NextGenerationDate: scheduledDate,
			AutoFundEnabled:    req.AutoFundEnabled,
			AutoFundLeadHours:  leadHours,
		}

		if err := database.DB.Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(series).Error; err != nil {
				return err
			}
			return GenerateUpcomingBookings(series.ID.String(), GenerateAheadCount, tx)
		}); err != nil {
			return nil, fmt.Errorf("creating recurring booking series: %w", err)
		}

		var booking models.Booking
		if err := database.DB.Where("recurring_series_id = ? AND scheduled_date = ? AND scheduled_time = ?", series.ID, scheduledDate, req.ScheduledTime).First(&booking).Error; err != nil {
			return nil, err
		}

		paymentResp, err := InitiatePaymentForBooking(clientID, booking.ID)
		if err != nil {
			return nil, fmt.Errorf("initiating payment: %w", err)
		}
		return buildCreateBookingResponse(clientID, booking.ID, paymentResp)
	}

	autoFundEnabled, autoFundLeadHours := resolveBookingAutoFundSettings(req, 24)

	booking := &models.Booking{
		ClientID:          clientID,
		ServiceID:         serviceID,
		AddressID:         addressID,
		Status:            string(dto.BookingStatusDraft),
		ScheduledDate:     scheduledDate,
		ScheduledTime:     req.ScheduledTime,
		Frequency:         req.Frequency,
		Notes:             req.Notes,
		BasePrice:         service.BasePrice,
		ExtrasTotal:       extrasTotal,
		PromoDiscount:     0,
		ExpressSurcharge:  expressSurcharge,
		IsExpress:         isExpress,
		TotalPrice:        service.BasePrice + extrasTotal + expressSurcharge,
		AutoFundEnabled:   autoFundEnabled,
		AutoFundLeadHours: autoFundLeadHours,
		BringOwnSupplies:  req.BringOwnSupplies,
		SessionHours: func() int {
			if req.SessionHours > 0 {
				return req.SessionHours
			}
			return 2
		}(),
	}

	if err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(booking).Error; err != nil {
			return err
		}

		for i := range bookingExtras {
			bookingExtras[i].BookingID = booking.ID
			if err := tx.Create(&bookingExtras[i]).Error; err != nil {
				return err
			}
		}

		if err := TransitionBookingStatus(tx, booking, string(dto.BookingStatusDraft), "initial draft booking created", "client"); err != nil {
			return err
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("creating booking: %w", err)
	}

	paymentResp, err := InitiatePaymentForBooking(clientID, booking.ID)
	if err != nil {
		return nil, fmt.Errorf("initiating payment: %w", err)
	}
	return buildCreateBookingResponse(clientID, booking.ID, paymentResp)
}

// buildCreateBookingResponse loads the fresh booking detail and folds in the
// payment outcome (either "charged immediately" or a Stripe checkout_url to
// redirect the client to) into a single response payload.
func createCustomBookingSeries(clientID uuid.UUID, req dto.CreateBookingRequest, customDates []time.Time, serviceID, addressID uuid.UUID, service *models.Service, settings *models.PlatformSettings) (*dto.CreateBookingResponse, error) {
	if strings.TrimSpace(req.ScheduledTime) == "" {
		return nil, errors.New("scheduled_time is required")
	}

	sort.Slice(customDates, func(i, j int) bool { return customDates[i].Before(customDates[j]) })
	firstBookingID := uuid.Nil

	customDateStrings := make([]string, 0, len(customDates))
	for _, selectedDate := range customDates {
		customDateStrings = append(customDateStrings, selectedDate.Format("2006-01-02"))
	}

	for _, selectedDate := range customDates {
		if err := validateBookingSchedule(selectedDate, req.ScheduledTime, settings); err != nil {
			return nil, err
		}
		_, extrasTotal, bookingExtras, err := buildBookingExtras(serviceID, req.Extras)
		if err != nil {
			return nil, err
		}

		autoFundEnabled, autoFundLeadHours := resolveBookingAutoFundSettings(req, 24)

		booking := &models.Booking{
			ClientID:          clientID,
			ServiceID:         serviceID,
			AddressID:         addressID,
			Status:            string(dto.BookingStatusDraft),
			ScheduledDate:     selectedDate,
			ScheduledTime:     req.ScheduledTime,
			Frequency:         "custom",
			CustomDates:       serializeBookingCustomDates(customDateStrings),
			Notes:             req.Notes,
			BasePrice:         service.BasePrice,
			ExtrasTotal:       extrasTotal,
			PromoDiscount:     0,
			TotalPrice:        service.BasePrice + extrasTotal,
			ExpressSurcharge:  0,
			AutoFundEnabled:   autoFundEnabled,
			AutoFundLeadHours: autoFundLeadHours,
			BringOwnSupplies:  req.BringOwnSupplies,
			SessionHours: func() int {
				if req.SessionHours > 0 {
					return req.SessionHours
				}
				return 2
			}(),
		}

		if err := database.DB.Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(booking).Error; err != nil {
				return err
			}
			for i := range bookingExtras {
				bookingExtras[i].BookingID = booking.ID
				if err := tx.Create(&bookingExtras[i]).Error; err != nil {
					return err
				}
			}
			if err := TransitionBookingStatus(tx, booking, string(dto.BookingStatusDraft), "custom booking created", "client"); err != nil {
				return err
			}
			return nil
		}); err != nil {
			return nil, fmt.Errorf("creating custom booking: %w", err)
		}
		if firstBookingID == uuid.Nil {
			firstBookingID = booking.ID
		}
	}
	if firstBookingID == uuid.Nil {
		return nil, errors.New("no custom bookings were created")
	}
	paymentResp, err := InitiatePaymentForBooking(clientID, firstBookingID)
	if err != nil {
		return nil, fmt.Errorf("initiating payment: %w", err)
	}
	return buildCreateBookingResponse(clientID, firstBookingID, paymentResp)
}

func buildCreateBookingResponse(clientID, bookingID uuid.UUID, paymentResp *dto.InitiatePaymentResponse) (*dto.CreateBookingResponse, error) {
	detail, err := GetBookingDetail(clientID, bookingID)
	if err != nil {
		return nil, err
	}
	return &dto.CreateBookingResponse{
		BookingDetailResponse: *detail,
		PaymentStatus:         paymentResp.PaymentStatus,
		Charged:               paymentResp.Charged,
		CheckoutURL:           paymentResp.CheckoutURL,
	}, nil
}

func getActiveService(serviceID uuid.UUID) (*models.Service, error) {
	var service models.Service
	if err := database.DB.Where("id = ? AND is_active = ?", serviceID, true).First(&service).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("service not found")
		}
		return nil, err
	}
	return &service, nil
}

func getClientAddress(clientID, addressID uuid.UUID) (*models.Address, error) {
	var address models.Address
	if err := database.DB.Where("id = ? AND user_id = ?", addressID, clientID).First(&address).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("address not found")
		}
		return nil, err
	}
	return &address, nil
}

func buildBookingExtras(serviceID uuid.UUID, extrasReq []dto.BookingExtraRequest) ([]models.ServiceExtra, int64, []models.BookingExtra, error) {
	if len(extrasReq) == 0 {
		return nil, 0, nil, nil
	}

	serviceExtraIDs := make([]uuid.UUID, 0, len(extrasReq))
	quantities := make(map[uuid.UUID]int)
	for _, item := range extrasReq {
		extraID, err := uuid.Parse(item.ServiceExtraID)
		if err != nil {
			return nil, 0, nil, errors.New("invalid service_extra_id")
		}
		serviceExtraIDs = append(serviceExtraIDs, extraID)
		quantities[extraID] = item.Quantity
	}

	var extras []models.ServiceExtra
	if err := database.DB.Where("id IN ? AND service_id = ? AND is_active = ?", serviceExtraIDs, serviceID, true).
		Find(&extras).Error; err != nil {
		return nil, 0, nil, err
	}

	if len(extras) != len(extrasReq) {
		return nil, 0, nil, errors.New("one or more extras are invalid for this service")
	}

	var extrasTotal int64
	bookingExtras := make([]models.BookingExtra, 0, len(extras))
	for _, extra := range extras {
		qty := quantities[extra.ID]
		extrasTotal += extra.Price * int64(qty)
		bookingExtras = append(bookingExtras, models.BookingExtra{
			ServiceExtraID: extra.ID,
			Quantity:       qty,
			PriceAtBooking: extra.Price,
		})
	}

	return extras, extrasTotal, bookingExtras, nil
}

func CalculateBookingPrice(clientID, bookingID uuid.UUID) (*dto.CalculatePriceResponse, error) {
	booking, err := getBookingForClient(clientID, bookingID)
	if err != nil {
		return nil, err
	}

	extras, err := getBookingExtras(bookingID)
	if err != nil {
		return nil, err
	}

	extrasTotal := CalculateExtrasTotal(extras)
	breakdown := CalculateBookingTotals(booking.BasePrice, extrasTotal, booking.PromoDiscount)

	booking.ExtrasTotal = extrasTotal
	booking.TotalPrice = breakdown.TotalPrice
	if err := database.DB.Save(booking).Error; err != nil {
		return nil, fmt.Errorf("saving recalculated price: %w", err)
	}

	return &breakdown, nil
}

func ApplyPromo(clientID, bookingID uuid.UUID, promoCode string) (*dto.CalculatePriceResponse, error) {
	booking, err := getBookingForClient(clientID, bookingID)
	if err != nil {
		return nil, err
	}

	if promoCode == "" {
		return nil, errors.New("promo code cannot be empty")
	}

	discount, err := ApplyPromoCode(promoCode, booking.BasePrice+booking.ExtrasTotal)
	if err != nil {
		return nil, err
	}

	booking.PromoDiscount = discount
	booking.TotalPrice = booking.BasePrice + booking.ExtrasTotal - discount
	if booking.TotalPrice < 0 {
		booking.TotalPrice = 0
	}
	if err := database.DB.Save(booking).Error; err != nil {
		return nil, fmt.Errorf("applying promo: %w", err)
	}

	breakdown := CalculateBookingTotals(booking.BasePrice, booking.ExtrasTotal, booking.PromoDiscount)
	return &breakdown, nil
}

// PayBooking charges a booking against one of the client's previously saved
// Stripe payment methods (added via a prior Checkout session). It performs a
// real off-session charge through Stripe — it never marks a booking paid
// without Stripe confirming the money actually moved. If the payment method
// isn't a Stripe card yet (e.g. it was registered through the legacy
// /client/payment-methods endpoint without ever completing a real Stripe
// checkout), the client is asked to pay via checkout instead so a real card
// gets attached to their account first.
func PayBooking(clientID, bookingID, paymentMethodID uuid.UUID) (*dto.CreateBookingResponse, error) {
	booking, err := getBookingForClient(clientID, bookingID)
	if err != nil {
		return nil, err
	}

	if booking.Status != string(dto.BookingStatusDraft) &&
		booking.Status != string(dto.BookingStatusPendingPayment) &&
		booking.Status != string(dto.BookingStatusPaymentFailed) {
		return nil, errors.New("booking is not in a payable state")
	}

	paymentMethod, err := getPaymentMethodForClient(clientID, paymentMethodID)
	if err != nil {
		return nil, err
	}
	if paymentMethod.Provider != "stripe" {
		return nil, errors.New("this payment method isn't linked to Stripe yet — pay via checkout first to securely save a card")
	}

	var profile models.ClientProfile
	if err := database.DB.Where("user_id = ?", clientID).First(&profile).Error; err != nil || profile.StripeCustomerID == nil || *profile.StripeCustomerID == "" {
		return nil, errors.New("no Stripe customer on file for this account — pay via checkout first")
	}

	paymentResp, err := chargeSavedCard(booking, &profile, paymentMethod)
	if err != nil {
		return nil, fmt.Errorf("processing payment: %w", err)
	}

	return buildCreateBookingResponse(clientID, booking.ID, paymentResp)
}

func incrementClientTotalSpent(tx *gorm.DB, clientID uuid.UUID, amount int64) error {
	if amount <= 0 {
		return nil
	}

	var profile models.ClientProfile
	err := tx.Where("user_id = ?", clientID).First(&profile).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			profile = models.ClientProfile{UserID: clientID, TotalSpent: amount}
			return tx.Create(&profile).Error
		}
		return fmt.Errorf("fetching client profile for spend update: %w", err)
	}

	return tx.Model(&profile).UpdateColumn("total_spent", gorm.Expr("total_spent + ?", amount)).Error
}

// decrementClientTotalSpent reverses a prior incrementClientTotalSpent when
// a paid booking is cancelled — a cancellation should never count toward
// how much a client has "spent". amount is the ORIGINAL captured payment
// amount (not the refund amount, which may be smaller after a
// cancellation fee) — the client's total_spent should reflect real
// completed/in-flight spend, not include any part of a cancelled booking,
// fee or no fee. Clamped at 0 so this can never go negative even if called
// more than once for the same booking (e.g. a retried cancellation).
func decrementClientTotalSpent(tx *gorm.DB, clientID uuid.UUID, amount int64) error {
	if amount <= 0 {
		return nil
	}

	var profile models.ClientProfile
	if err := tx.Where("user_id = ?", clientID).First(&profile).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// Nothing to reverse.
			return nil
		}
		return fmt.Errorf("fetching client profile for spend update: %w", err)
	}

	newTotal := profile.TotalSpent - amount
	if newTotal < 0 {
		newTotal = 0
	}
	return tx.Model(&profile).UpdateColumn("total_spent", newTotal).Error
}

func InvokeMatchingEngineAsync(bookingID uuid.UUID) {
	// Delegate to the real matching engine implementation in matching_service.go
	// Call TriggerMatchingEngineByID in a goroutine to avoid blocking the transaction.
	go func(id uuid.UUID) {
		if cnt, err := TriggerMatchingEngineByID(id.String()); err != nil {
			log.Printf("matching engine error for booking=%s: %v", id, err)
		} else {
			log.Printf("matching engine notified %d cleaners for booking=%s", cnt, id)
		}
	}(bookingID)
}

func getPaymentMethodForClient(clientID, paymentMethodID uuid.UUID) (*models.PaymentMethod, error) {
	var method models.PaymentMethod
	if err := database.DB.Where("id = ? AND user_id = ?", paymentMethodID, clientID).First(&method).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("payment method not found")
		}
		return nil, err
	}
	return &method, nil
}

func getBookingForClient(clientID, bookingID uuid.UUID) (*models.Booking, error) {
	var booking models.Booking
	if err := database.DB.Where("id = ? AND client_id = ?", bookingID, clientID).First(&booking).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("booking not found")
		}
		return nil, err
	}
	return &booking, nil
}

func getBookingExtras(bookingID uuid.UUID) ([]models.BookingExtra, error) {
	var extras []models.BookingExtra
	if err := database.DB.Where("booking_id = ?", bookingID).Find(&extras).Error; err != nil {
		return nil, err
	}
	return extras, nil
}

func bookingStatusesForFilter(statusFilter string) []string {
	switch strings.ToLower(strings.TrimSpace(statusFilter)) {
	case "upcoming":
		return []string{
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
	case "active":
		return []string{
			string(dto.BookingStatusConfirmed),
			string(dto.BookingStatusOnTheWay),
			string(dto.BookingStatusInProgress),
			string(dto.BookingStatusReviewing),
			string(dto.BookingStatusDisputed),
		}
	case "past":
		return []string{string(dto.BookingStatusCompleted), string(dto.BookingStatusReviewing), string(dto.BookingStatusReviewed)}
	case "cancelled":
		return []string{string(dto.BookingStatusCancelledFullRefund), string(dto.BookingStatusCancelledWithFee), string(dto.BookingStatusBookingExpired)}
	default:
		return nil
	}
}

func ListBookings(clientID uuid.UUID, statusFilter string, page, limit int) (*dto.BookingListResponse, error) {
	query := database.DB.Model(&models.Booking{}).Where("client_id = ?", clientID)
	if statusFilter != "" {
		if vals := bookingStatusesForFilter(statusFilter); len(vals) > 0 {
			query = query.Where("status IN ?", vals)
		}
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, fmt.Errorf("counting bookings: %w", err)
	}

	if page < 1 {
		page = 1
	}
	if limit <= 0 {
		limit = 20
	}

	var bookings []models.Booking
	if err := query.Order("created_at DESC").Limit(limit).Offset((page - 1) * limit).Find(&bookings).Error; err != nil {
		return nil, fmt.Errorf("listing bookings: %w", err)
	}

	groupedBookings := collapseCustomBookingRows(bookings)
	groupedBookings = collapseRecurringSeriesRows(groupedBookings)

	cleanerNames := map[string]string{}
	cleanerIDs := make([]uuid.UUID, 0, len(groupedBookings))
	for _, booking := range groupedBookings {
		if booking.CleanerID != nil {
			cleanerIDs = append(cleanerIDs, *booking.CleanerID)
		}
	}
	if len(cleanerIDs) > 0 {
		var rows []struct {
			ID       uuid.UUID
			FullName string
		}
		if err := database.DB.Table("users").Select("id, full_name").Where("id IN ?", cleanerIDs).Scan(&rows).Error; err == nil {
			for _, row := range rows {
				cleanerNames[row.ID.String()] = row.FullName
			}
		}
	}

	items := make([]dto.BookingListItem, 0, len(groupedBookings))
	for _, booking := range groupedBookings {
		serviceName, deutschName, _, _ := getServiceName(booking.ServiceID)
		customDates, _ := parseBookingCustomDates(booking.CustomDates)
		var recurringSeriesID *string
		if booking.RecurringSeriesID != nil {
			id := booking.RecurringSeriesID.String()
			recurringSeriesID = &id
		}
		cleanerName := ""
		if booking.CleanerID != nil {
			cleanerName = cleanerNames[booking.CleanerID.String()]
		}
		items = append(items, dto.BookingListItem{
			ID:                 booking.ID.String(),
			ServiceName:        serviceName,
			DeutschServiceName: deutschName,
			ScheduledDate:      bookingPrimaryScheduledDate(booking),
			ScheduledTime:      booking.ScheduledTime,
			Status:             booking.Status,
			TotalPrice:         booking.TotalPrice,
			CustomDates:        customDates,
			CleanerName:        cleanerName,
			RecurringSeriesID:  recurringSeriesID,
		})
	}

	totalPages := int((total + int64(limit) - 1) / int64(limit))
	return &dto.BookingListResponse{
		Items: items,
		Meta: dto.BookingPaginationMeta{
			Total:      total,
			Page:       page,
			Limit:      limit,
			TotalPages: totalPages,
		},
	}, nil
}

func getServiceName(serviceID uuid.UUID) (string, *string, *string, error) {
	var service models.Service
	if err := database.DB.Select("name, deutsch_service_name, deutsch_description").First(&service, "id = ?", serviceID).Error; err != nil {
		return "", nil, nil, err
	}
	return service.Name, service.DeutschServiceName, service.DeutschDescription, nil
}

func GetBookingDetail(clientID, bookingID uuid.UUID) (*dto.BookingDetailResponse, error) {
	booking, err := getBookingForClient(clientID, bookingID)
	if err != nil {
		return nil, err
	}
	// For custom-frequency bookings, preserve the logical grouping but also
	// surface per-date booking occurrences so the UI can show which dates
	// are paid vs awaiting payment.
	var customOccurrences []dto.CustomDateStatus
	if strings.EqualFold(booking.Frequency, "custom") {
		var customGroup []models.Booking
		if err := database.DB.Where("client_id = ? AND service_id = ? AND address_id = ? AND frequency = ? AND custom_dates = ?", clientID, booking.ServiceID, booking.AddressID, booking.Frequency, booking.CustomDates).Order("scheduled_date asc").Find(&customGroup).Error; err == nil && len(customGroup) > 0 {
			for _, b := range customGroup {
				customOccurrences = append(customOccurrences, dto.CustomDateStatus{
					BookingID:     b.ID.String(),
					Date:          b.ScheduledDate.Format("2006-01-02"),
					Status:        b.Status,
					DisplayStatus: recurringOccurrenceDisplayStatus(b.Status),
					Paid:          bookingOccurrencePaidState(b.Status, b.PaymentID),
				})
			}
		}
	}

	serviceName, deutschName, deutschDesc, err := getServiceName(booking.ServiceID)
	if err != nil {
		return nil, err
	}

	address, err := getClientAddress(clientID, booking.AddressID)
	if err != nil {
		return nil, err
	}

	extras, err := getBookingExtraResponses(booking.ID)
	if err != nil {
		return nil, err
	}

	var paymentID *string
	if booking.PaymentID != nil {
		id := booking.PaymentID.String()
		paymentID = &id
	}

	autoFundEnabled := booking.AutoFundEnabled
	autoFundLeadHours := booking.AutoFundLeadHours
	if !autoFundEnabled && booking.RecurringSeriesID != nil {
		var series models.RecurringSeries
		if err := database.DB.First(&series, "id = ?", *booking.RecurringSeriesID).Error; err == nil {
			autoFundEnabled = series.AutoFundEnabled
			autoFundLeadHours = series.AutoFundLeadHours
		}
	}

	var cleanerID *string
	var cleanerSummary *dto.BookingCleanerSummary
	if booking.CleanerID != nil {
		id := booking.CleanerID.String()
		cleanerID = &id

		summary, err := getBookingCleanerSummary(*booking.CleanerID)
		if err != nil {
			// don't fail the whole booking-detail call over a cleaner-summary hiccup —
			// the client still gets cleaner_id and can fall back to it
			log.Printf("could not load cleaner summary for booking=%s cleaner=%s: %v", booking.ID, *booking.CleanerID, err)
		} else {
			cleanerSummary = summary
		}
	}

	customDates := []string{booking.ScheduledDate.Format("2006-01-02")}
	if booking.Frequency == "custom" {
		if parsed, err := parseBookingCustomDates(booking.CustomDates); err == nil && len(parsed) > 0 {
			customDates = parsed
		}
	}
	var recurringSeriesID *string
	if booking.RecurringSeriesID != nil {
		id := booking.RecurringSeriesID.String()
		recurringSeriesID = &id
	}
	return &dto.BookingDetailResponse{
		ID:                        booking.ID.String(),
		Status:                    booking.Status,
		ServiceName:               serviceName,
		DeutschServiceName:        deutschName,
		DeutschServiceDescription: deutschDesc,
		Address: dto.AddressResponse{
			ID:           address.ID.String(),
			Label:        address.Label,
			AddressLine1: address.AddressLine1,
			AddressLine2: address.AddressLine2,
			City:         address.City,
			State:        address.State,
			PostalCode:   address.PostalCode,
			Country:      address.Country,
			Lat:          address.Lat,
			Lng:          address.Lng,
			IsDefault:    address.IsDefault,
			CreatedAt:    address.CreatedAt,
			UpdatedAt:    address.UpdatedAt,
		},
		ScheduledDate:      booking.ScheduledDate.Format("2006-01-02"),
		ScheduledTime:      booking.ScheduledTime,
		Frequency:          booking.Frequency,
		CustomDates:        customDates,
		CustomDateStatuses: customOccurrences,
		Notes:              booking.Notes,
		BasePrice:          booking.BasePrice,
		ExtrasTotal:        booking.ExtrasTotal,
		PromoDiscount:      booking.PromoDiscount,
		TotalPrice:         booking.TotalPrice,
		Extras:             extras,
		PaymentID:          paymentID,
		RecurringSeriesID:  recurringSeriesID,
		CleanerID:          cleanerID,
		Cleaner:            cleanerSummary,
		AutoFundEnabled:    autoFundEnabled,
		AutoFundLeadHours:  autoFundLeadHours,
		BringOwnSupplies:   booking.BringOwnSupplies,
		PreferredStartTime: booking.ScheduledTime,
		SessionHours:       booking.SessionHours,
	}, nil
}

func getBookingExtraResponses(bookingID uuid.UUID) ([]dto.BookingExtraResponse, error) {
	type extraRow struct {
		ID             uuid.UUID
		ServiceExtraID uuid.UUID
		Name           string
		DeutschName    *string
		Quantity       int
		PriceAtBooking int64
	}

	var rows []extraRow
	if err := database.DB.Table("booking_extras").Select("booking_extras.id, booking_extras.service_extra_id, service_extras.name, service_extras.deutsch_extra_name as deutsch_name, booking_extras.quantity, booking_extras.price_at_booking").
		Joins("JOIN service_extras ON service_extras.id = booking_extras.service_extra_id").
		Where("booking_extras.booking_id = ?", bookingID).
		Scan(&rows).Error; err != nil {
		return nil, err
	}

	result := make([]dto.BookingExtraResponse, 0, len(rows))
	for _, row := range rows {
		result = append(result, dto.BookingExtraResponse{
			ID:               row.ID.String(),
			ServiceExtraID:   row.ServiceExtraID.String(),
			Name:             row.Name,
			DeutschExtraName: row.DeutschName,
			Quantity:         row.Quantity,
			PriceAtBooking:   row.PriceAtBooking,
		})
	}
	return result, nil
}

func GetBookingTracking(clientID, bookingID uuid.UUID) (*dto.BookingTrackingResponse, error) {
	booking, err := getBookingForClient(clientID, bookingID)
	if err != nil {
		return nil, err
	}

	if booking.Status != string(dto.BookingStatusOnTheWay) && booking.Status != string(dto.BookingStatusInProgress) {
		return &dto.BookingTrackingResponse{
			Trackable: false,
			Reason:    "Cleaner not yet on the way",
		}, nil
	}

	if booking.CleanerID == nil {
		return &dto.BookingTrackingResponse{
			Trackable: false,
			Reason:    "cleaner not assigned",
		}, nil
	}

	var loc models.CleanerLocation
	if err := database.DB.Where("cleaner_id = ?", booking.CleanerID).First(&loc).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &dto.BookingTrackingResponse{
				Trackable: false,
				Reason:    "cleaner location unavailable",
			}, nil
		}
		return nil, err
	}

	return &dto.BookingTrackingResponse{
		Trackable: true,
		Reason:    "tracking available",
		Lat:       &loc.Lat,
		Lng:       &loc.Lng,
	}, nil
}

func ModifyBooking(clientID, bookingID uuid.UUID, req dto.ModifyBookingRequest) (*dto.BookingDetailResponse, error) {
	booking, err := getBookingForClient(clientID, bookingID)
	if err != nil {
		return nil, err
	}

	platformSettings, err := GetPlatformSettings()
	if err != nil {
		return nil, err
	}
	loc := businessLocationFor(platformSettings)
	now := time.Now().In(loc)
	revisionTime, err := scheduledTimeInLocation(booking.ScheduledDate, booking.ScheduledTime, loc)
	if err != nil {
		return nil, err
	}
	isScheduleChange := req.ScheduledDate != nil || req.ScheduledTime != nil || req.CustomDates != nil
	if isScheduleChange {
		paid, err := bookingHasSettledPayment(database.DB, booking)
		if err != nil {
			return nil, fmt.Errorf("checking booking payment before reschedule: %w", err)
		}
		if !paid {
			return nil, errors.New("This booking has not been paid yet. Please complete payment before rescheduling it.")
		}
		if !isClientReschedulableBookingStatus(booking.Status) {
			return nil, errors.New("booking can no longer be rescheduled after work has started or the booking has ended")
		}
		if !revisionTime.Before(now) && revisionTime.Sub(now) < 24*time.Hour {
			return nil, errors.New("booking may only be rescheduled more than 24 hours before scheduled time")
		}
	} else if revisionTime.Before(now) {
		return nil, errors.New("overdue bookings must be moved to a future date")
	} else if revisionTime.Sub(now) < 24*time.Hour {
		return nil, errors.New("booking may only be modified more than 24 hours before scheduled time")
	}

	updates := map[string]interface{}{}
	if req.ScheduledDate != nil {
		scheduledDate, err := time.Parse("2006-01-02", *req.ScheduledDate)
		if err != nil {
			return nil, errors.New("scheduled_date must be in YYYY-MM-DD format")
		}
		updates["scheduled_date"] = scheduledDate
	}
	if req.ScheduledTime != nil {
		if strings.TrimSpace(*req.ScheduledTime) == "" {
			return nil, errors.New("scheduled_time cannot be empty")
		}
		updates["scheduled_time"] = *req.ScheduledTime
	}
	if req.AddressID != nil {
		addressID, err := uuid.Parse(*req.AddressID)
		if err != nil {
			return nil, errors.New("invalid address id")
		}
		if _, err := getClientAddress(clientID, addressID); err != nil {
			return nil, err
		}
		updates["address_id"] = addressID
	}
	if req.CustomDates != nil {
		if booking.Frequency != "custom" {
			return nil, errors.New("custom_dates can only be updated for custom jobs")
		}
		normalized, err := normalizeCustomDateList(req.CustomDates)
		if err != nil {
			return nil, err
		}
		if len(normalized) == 0 {
			return nil, errors.New("custom_dates cannot be empty")
		}
		futureDates := make([]string, 0, len(normalized))
		for _, value := range normalized {
			_, err := time.Parse("2006-01-02", value)
			if err != nil {
				return nil, err
			}
			if value < now.Format("2006-01-02") {
				continue
			}
			futureDates = append(futureDates, value)
		}
		if len(futureDates) == 0 {
			return nil, errors.New("all custom dates are already completed and cannot be edited")
		}
		updates["custom_dates"] = serializeBookingCustomDates(futureDates)
		if earliest, err := time.Parse("2006-01-02", futureDates[0]); err == nil {
			updates["scheduled_date"] = earliest
		}
	}

	if isScheduleChange {
		candidateDate := booking.ScheduledDate
		if value, ok := updates["scheduled_date"].(time.Time); ok {
			candidateDate = value
		}
		candidateTime := booking.ScheduledTime
		if value, ok := updates["scheduled_time"].(string); ok {
			candidateTime = value
		}
		if booking.Frequency == "custom" {
			customDates, ok := updates["custom_dates"].(string)
			if !ok {
				return nil, errors.New("custom_dates are required to reschedule a custom booking")
			}
			parsedDates, err := parseBookingCustomDates(customDates)
			if err != nil {
				return nil, err
			}
			for _, dateValue := range parsedDates {
				customDate, err := time.Parse("2006-01-02", dateValue)
				if err != nil {
					return nil, err
				}
				if err := validateBookingSchedule(customDate, candidateTime, platformSettings); err != nil {
					return nil, err
				}
			}
			firstDate, err := time.Parse("2006-01-02", parsedDates[0])
			if err != nil {
				return nil, err
			}
			candidateDate = firstDate
		} else if err := validateBookingSchedule(candidateDate, candidateTime, platformSettings); err != nil {
			return nil, err
		}
		candidateAt, err := scheduledTimeInLocation(candidateDate, candidateTime, loc)
		if err != nil {
			return nil, err
		}
		if !candidateAt.After(now) {
			return nil, errors.New("rescheduled date and time must be in the future")
		}
	}

	var assignedCleanerID *uuid.UUID
	if len(updates) > 0 && isScheduleChange {
		err := database.DB.Transaction(func(tx *gorm.DB) error {
			var locked models.Booking
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND client_id = ?", booking.ID, clientID).First(&locked).Error; err != nil {
				return errors.New("booking not found")
			}
			if !isClientReschedulableBookingStatus(locked.Status) {
				return errors.New("booking can no longer be rescheduled after work has started or the booking has ended")
			}
			paid, err := bookingHasSettledPayment(tx, &locked)
			if err != nil {
				return fmt.Errorf("checking booking payment before reschedule: %w", err)
			}
			if !paid {
				return errors.New("This booking has not been paid yet. Please complete payment before rescheduling it.")
			}
			assignedCleanerID = locked.CleanerID
			if err := tx.Model(&locked).Updates(updates).Error; err != nil {
				return fmt.Errorf("updating booking: %w", err)
			}
			if assignedCleanerID == nil {
				if err := tx.Model(&models.BookingNotification{}).
					Where("booking_id = ? AND status = ?", locked.ID, "sent").
					Updates(map[string]interface{}{"status": "expired_superseded", "responded_at": time.Now()}).Error; err != nil {
					return fmt.Errorf("superseding old cleaner offers: %w", err)
				}
				if locked.Status != string(dto.BookingStatusMatching) {
					return TransitionBookingStatus(tx, &locked, string(dto.BookingStatusMatching), "client rescheduled unassigned booking", "client")
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	} else if len(updates) > 0 {
		if err := database.DB.Model(booking).Updates(updates).Error; err != nil {
			return nil, fmt.Errorf("updating booking: %w", err)
		}
	}

	if len(req.AddExtras) > 0 {
		if err := addExtrasToBooking(booking, req.AddExtras); err != nil {
			return nil, err
		}
	}
	if isScheduleChange && assignedCleanerID == nil && booking.CleanerID == nil {
		if _, err := TriggerMatchingEngine(booking.ID); err != nil {
			log.Printf("[booking_modify] matching retry failed for rescheduled booking=%s: %v", booking.ID, err)
		}
	}
	if isScheduleChange && assignedCleanerID != nil {
		updatedDate := booking.ScheduledDate
		if value, ok := updates["scheduled_date"].(time.Time); ok {
			updatedDate = value
		}
		updatedTime := booking.ScheduledTime
		if value, ok := updates["scheduled_time"].(string); ok {
			updatedTime = value
		}
		if err := DispatchNotification(DispatchParams{
			UserID:    assignedCleanerID.String(),
			EventType: models.EventBookingScheduleChanged,
			Title:     "Booking date updated",
			Body:      fmt.Sprintf("The client updated the booking schedule to %s at %s. Please review the updated appointment.", updatedDate.Format("2006-01-02"), updatedTime),
			Data: map[string]interface{}{
				"booking_id":     booking.ID.String(),
				"scheduled_date": updatedDate.Format("2006-01-02"),
				"scheduled_time": updatedTime,
			},
		}, nil); err != nil {
			log.Printf("[booking_modify] failed to notify assigned cleaner=%s for booking=%s: %v", assignedCleanerID, booking.ID, err)
		}
	}

	return GetBookingDetail(clientID, booking.ID)
}

func isClientReschedulableBookingStatus(status string) bool {
	switch status {
	case string(dto.BookingStatusPaymentHeld), string(dto.BookingStatusMatching), string(dto.BookingStatusNotified), string(dto.BookingStatusUnassignedAdminEsc), string(dto.BookingStatusConfirmed):
		return true
	default:
		return false
	}
}

func bookingHasSettledPayment(db *gorm.DB, booking *models.Booking) (bool, error) {
	if booking.PaymentID == nil {
		return false, nil
	}
	var payment models.Payment
	err := db.Where("id = ? AND booking_id = ? AND client_id = ?", *booking.PaymentID, booking.ID, booking.ClientID).First(&payment).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return isSettledPaymentStatus(payment.Status), nil
}

func isSettledPaymentStatus(status string) bool {
	return status == PaymentStatusHeld || status == PaymentStatusCaptured
}

func scheduledTimeInLocation(date time.Time, scheduledTime string, location *time.Location) (time.Time, error) {
	parsedTime, err := time.Parse("15:04", strings.TrimSpace(scheduledTime))
	if err != nil {
		return time.Time{}, errors.New("scheduled_time must be in HH:MM format")
	}
	return time.Date(date.Year(), date.Month(), date.Day(), parsedTime.Hour(), parsedTime.Minute(), 0, 0, location), nil
}

// addExtrasToBooking appends new extras to a booking without ever removing or
// duplicating existing ones. Any requested extra already attached to the
// booking is silently skipped — extras are additive-only by design.
func addExtrasToBooking(booking *models.Booking, req []dto.BookingExtraRequest) error {
	normalized := normalizeBookingExtras(req)
	if len(normalized) == 0 {
		return nil
	}

	var existing []models.BookingExtra
	if err := database.DB.Where("booking_id = ?", booking.ID).Find(&existing).Error; err != nil {
		return fmt.Errorf("loading existing extras: %w", err)
	}
	alreadyAdded := make(map[uuid.UUID]bool, len(existing))
	for _, e := range existing {
		alreadyAdded[e.ServiceExtraID] = true
	}

	toAdd := make([]dto.BookingExtraRequest, 0, len(normalized))
	for _, item := range normalized {
		extraID, err := uuid.Parse(item.ServiceExtraID)
		if err != nil {
			return errors.New("invalid service_extra_id")
		}
		if alreadyAdded[extraID] {
			continue
		}
		toAdd = append(toAdd, item)
	}

	if len(toAdd) == 0 {
		return nil
	}

	_, addedTotal, bookingExtras, err := buildBookingExtras(booking.ServiceID, toAdd)
	if err != nil {
		return err
	}

	return database.DB.Transaction(func(tx *gorm.DB) error {
		for i := range bookingExtras {
			bookingExtras[i].BookingID = booking.ID
			if err := tx.Create(&bookingExtras[i]).Error; err != nil {
				return err
			}
		}

		booking.ExtrasTotal += addedTotal
		booking.TotalPrice = booking.BasePrice + booking.ExtrasTotal - booking.PromoDiscount
		if booking.TotalPrice < 0 {
			booking.TotalPrice = 0
		}
		if err := tx.Save(booking).Error; err != nil {
			return fmt.Errorf("updating booking totals: %w", err)
		}
		return nil
	})
}

// GetBookingAvailableExtras returns the full extras catalog for a booking's
// service, with each item flagged as already-added (locked, non-removable
// on the client) or available to add.
func GetBookingAvailableExtras(clientID, bookingID uuid.UUID) (*dto.BookingAvailableExtrasResponse, error) {
	booking, err := getBookingForClient(clientID, bookingID)
	if err != nil {
		return nil, err
	}

	var catalog []models.ServiceExtra
	if err := database.DB.Where("service_id = ? AND is_active = ?", booking.ServiceID, true).
		Order("name").Find(&catalog).Error; err != nil {
		return nil, fmt.Errorf("loading service extras: %w", err)
	}

	var existing []models.BookingExtra
	if err := database.DB.Where("booking_id = ?", booking.ID).Find(&existing).Error; err != nil {
		return nil, fmt.Errorf("loading booking extras: %w", err)
	}
	addedQty := make(map[uuid.UUID]int, len(existing))
	for _, e := range existing {
		addedQty[e.ServiceExtraID] = e.Quantity
	}

	items := make([]dto.BookingExtraOptionItem, 0, len(catalog))
	for _, extra := range catalog {
		qty, isAdded := addedQty[extra.ID]
		items = append(items, dto.BookingExtraOptionItem{
			ServiceExtraID: extra.ID.String(),
			Name:           extra.Name,
			Price:          extra.Price,
			Added:          isAdded,
			Quantity:       qty,
		})
	}

	return &dto.BookingAvailableExtrasResponse{
		BookingID: booking.ID.String(),
		ServiceID: booking.ServiceID.String(),
		Extras:    items,
	}, nil
}

func payoutContainsBookingID(payout *models.Payout, bookingID uuid.UUID) (bool, error) {
	if payout == nil || payout.BookingIDs == "" {
		return false, nil
	}

	var ids []string
	if err := json.Unmarshal([]byte(payout.BookingIDs), &ids); err != nil {
		return false, err
	}

	for _, id := range ids {
		if id == bookingID.String() {
			return true, nil
		}
	}
	return false, nil
}

func ensureCancelledBookingRefundAndPayout(tx *gorm.DB, booking *models.Booking, reason string) (*models.Refund, error) {
	var existingRefund models.Refund
	err := tx.Where("booking_id = ?", booking.ID).Order("created_at desc").First(&existingRefund).Error
	if err == nil {
		return &existingRefund, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	refundAmount := booking.TotalPrice
	feeDeducted := int64(0)
	paymentID := uuid.Nil
	if booking.PaymentID != nil {
		paymentID = *booking.PaymentID
		var payment models.Payment
		if err := tx.First(&payment, "id = ?", paymentID).Error; err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, err
			}
		} else {
			refundAmount = payment.Amount
			if payment.Amount > 0 && booking.TotalPrice > 0 && payment.Amount < booking.TotalPrice {
				feeDeducted = booking.TotalPrice - payment.Amount
			}
		}
	}

	var refund *models.Refund
	if refundAmount > 0 && paymentID != uuid.Nil {
		refund = &models.Refund{
			BookingID:   booking.ID,
			PaymentID:   paymentID,
			Amount:      refundAmount,
			FeeDeducted: feeDeducted,
			Reason:      reason,
			Status:      "pending",
		}
		if err := tx.Create(refund).Error; err != nil {
			return nil, err
		}

		// Same reasoning as the client-initiated cancel path: a cancelled
		// booking should never count toward the client's lifetime spend.
		// Reverse the full original captured amount (booking.TotalPrice),
		// not just the refund amount, since that full amount is what was
		// added when payment was captured.
		if err := decrementClientTotalSpent(tx, booking.ClientID, booking.TotalPrice); err != nil {
			return nil, err
		}
	}

	if booking.CleanerID == nil {
		return refund, nil
	}

	var payment models.Payment
	paymentLoaded := false
	if booking.PaymentID != nil {
		if err := tx.First(&payment, "id = ?", *booking.PaymentID).Error; err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, err
			}
		} else {
			paymentLoaded = true
		}
	}

	var existingPayouts []models.Payout
	if err := tx.Where("cleaner_id = ? AND status IN ?", *booking.CleanerID, []string{"pending", "held"}).Find(&existingPayouts).Error; err != nil {
		return nil, err
	}
	for _, payout := range existingPayouts {
		contains, err := payoutContainsBookingID(&payout, booking.ID)
		if err != nil {
			return nil, err
		}
		if contains {
			if paymentLoaded {
				holdReason := "Refund details pending"
				if payment.PayoutID == nil {
					payment.PayoutID = &payout.ID
				}
				payment.HeldForPayout = true
				payment.PayoutHoldReason = &holdReason
				if err := tx.Save(&payment).Error; err != nil {
					return nil, err
				}
			}
			return refund, nil
		}
	}

	payoutAmount := booking.TotalPrice
	if paymentLoaded && payment.Amount > 0 {
		payoutAmount = payment.Amount
	}
	if payoutAmount <= 0 {
		return refund, nil
	}

	bankSnapshot := ""
	var rate float64
	if booking.CleanerID != nil {
		if snapshot, err := SnapshotBankDetail(booking.CleanerID.String(), tx); err == nil {
			bankSnapshot = snapshot
		}
		rate = GetCommissionRate(booking.CleanerID.String(), tx)
	} else {
		rate = GetCommissionRate("", tx)
	}
	commission := int64(float64(payoutAmount) * rate)
	net := payoutAmount - commission
	holdReason := "Refund details pending"
	payout := &models.Payout{
		CleanerID:          *booking.CleanerID,
		Amount:             payoutAmount,
		NetAmount:          net,
		FeeDeducted:        0,
		Status:             "held",
		Source:             "system",
		Provider:           "bank",
		BankDetailSnapshot: bankSnapshot,
		BookingIDs:         fmt.Sprintf("[\"%s\"]", booking.ID.String()),
		PeriodStart:        time.Now(),
		PeriodEnd:          time.Now(),
		HoldReason:         &holdReason,
	}
	if err := tx.Create(payout).Error; err != nil {
		return nil, err
	}

	if paymentLoaded {
		if payment.PayoutID == nil {
			payment.PayoutID = &payout.ID
		}
		payment.HeldForPayout = true
		payment.PayoutHoldReason = &holdReason
		if err := tx.Save(&payment).Error; err != nil {
			return nil, err
		}
	}

	return refund, nil
}

func SubmitRefundAccountDetails(clientID, bookingID uuid.UUID, accountDetails string) error {
	trimmedDetails := strings.TrimSpace(accountDetails)
	if trimmedDetails == "" {
		return errors.New("account details are required")
	}

	var booking models.Booking
	if err := database.DB.First(&booking, "id = ?", bookingID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("booking not found")
		}
		return err
	}
	if booking.ClientID != clientID {
		return errors.New("booking not owned by this client")
	}

	var refund models.Refund
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("booking_id = ? AND status = ?", booking.ID, "pending").Order("created_at desc").First(&refund).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("no pending refund request found for this booking")
			}
			return err
		}

		now := time.Now()
		refund.ClientAccountDetails = trimmedDetails
		refund.ClientAccountDetailsSubmittedAt = &now
		if err := tx.Save(&refund).Error; err != nil {
			return err
		}

		if booking.CleanerID != nil {
			var payouts []models.Payout
			if err := tx.Where("cleaner_id = ?", *booking.CleanerID).Find(&payouts).Error; err != nil {
				return err
			}
			for _, payout := range payouts {
				contains, err := payoutContainsBookingID(&payout, booking.ID)
				if err != nil {
					return err
				}
				if !contains || payout.Status != "held" {
					continue
				}
				payout.Status = "pending"
				payout.HoldReason = nil
				if err := tx.Save(&payout).Error; err != nil {
					return err
				}
			}
		}

		message := &models.ChatMessage{
			BookingID:   booking.ID,
			SenderID:    clientID,
			SenderRole:  "client",
			MessageType: "text",
			Content:     "I submitted my refund account details for review.",
		}
		if err := tx.Create(message).Error; err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		return err
	}

	return nil
}

func CancelBooking(clientID, bookingID uuid.UUID, reason string) (*models.Refund, error) {
	normalizedReason := normalizeCancellationReason(reason)
	if normalizedReason == "" {
		return nil, errors.New("cancellation reason is required")
	}
	if len(normalizedReason) > 1000 {
		return nil, errors.New("cancellation reason must be 1000 characters or fewer")
	}

	var refund *models.Refund
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		var booking models.Booking
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND client_id = ?", bookingID, clientID).First(&booking).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("booking not found")
			}
			return err
		}
		if !cancellationStatusEligible(booking.Status) {
			return errors.New(cancellationStatusReason(booking.Status))
		}
		if booking.PaymentID == nil {
			return errors.New("no payment found to refund")
		}

		var payment models.Payment
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND booking_id = ? AND client_id = ?", *booking.PaymentID, booking.ID, clientID).First(&payment).Error; err != nil {
			return fmt.Errorf("loading booking payment: %w", err)
		}
		if payment.Provider != "stripe" {
			return errors.New("automatic cancellation refunds are only supported for Stripe payments")
		}
		if payment.Status != PaymentStatusHeld && payment.Status != PaymentStatusCaptured {
			return errors.New("booking payment is not in a refundable state")
		}
		if payment.Amount <= 0 {
			return errors.New("booking payment has no refundable amount")
		}

		var existingRefunds int64
		if err := tx.Model(&models.Refund{}).Where("payment_id = ? AND status IN ?", payment.ID, []string{"pending", "processed"}).Count(&existingRefunds).Error; err != nil {
			return fmt.Errorf("checking existing refunds: %w", err)
		}
		if existingRefunds > 0 {
			return errors.New("a refund has already been requested or processed for this payment")
		}

		var user models.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, "id = ?", clientID).Error; err != nil {
			return fmt.Errorf("locking client cancellation record: %w", err)
		}
		settings, err := FetchOrCreatePlatformSettings(tx)
		if err != nil {
			return fmt.Errorf("loading cancellation settings: %w", err)
		}
		var priorCancellations int64
		if err := tx.Model(&models.Booking{}).
			Where("client_id = ? AND id != ?", clientID, booking.ID).
			Where("status IN ?", []string{string(dto.BookingStatusCancelledFullRefund), string(dto.BookingStatusCancelledWithFee)}).
			Count(&priorCancellations).Error; err != nil {
			return fmt.Errorf("checking first-cancellation eligibility: %w", err)
		}

		canCancel, newStatus, refundAmount, feeDeducted, cancellationReason, err := evaluateCancellationPolicy(&booking, payment.Amount, settings, time.Now(), priorCancellations == 0)
		if err != nil {
			return err
		}
		if !canCancel {
			return errors.New(cancellationReason)
		}

		if refundAmount > 0 {
			if config.App.StripeSecretKey == "" {
				return errors.New("Stripe refunds are unavailable because Stripe is not configured")
			}
			paymentIntentID := ""
			if payment.StripePaymentIntentID != nil {
				paymentIntentID = strings.TrimSpace(*payment.StripePaymentIntentID)
			}
			if paymentIntentID == "" && payment.ProviderReference != nil {
				paymentIntentID = strings.TrimSpace(*payment.ProviderReference)
			}
			if paymentIntentID == "" {
				return errors.New("Stripe payment intent is missing; refund cannot be processed")
			}
			idempotencyKey := fmt.Sprintf("booking-cancel-%s-%s", booking.ID, payment.ID)
			stripeRefundID, err := CreateStripeRefundWithIdempotencyKey(paymentIntentID, refundAmount, config.App.StripeCurrency, map[string]string{
				"booking_id":  booking.ID.String(),
				"refund_type": "client_cancellation",
			}, idempotencyKey)
			if err != nil {
				return fmt.Errorf("Stripe refund failed; booking was not cancelled: %w", err)
			}
			refund = &models.Refund{
				BookingID:      booking.ID,
				PaymentID:      payment.ID,
				Amount:         refundAmount,
				FeeDeducted:    feeDeducted,
				Reason:         normalizedReason,
				Status:         "processed",
				StripeRefundID: &stripeRefundID,
			}
		} else {
			refund = &models.Refund{
				BookingID:   booking.ID,
				PaymentID:   payment.ID,
				Amount:      0,
				FeeDeducted: feeDeducted,
				Reason:      normalizedReason,
				Status:      "processed",
			}
		}

		if err := TransitionBookingStatus(tx, &booking, newStatus, normalizedReason, "client"); err != nil {
			return err
		}
		if err := tx.Create(refund).Error; err != nil {
			return err
		}
		if refundAmount >= payment.Amount {
			payment.Status = PaymentStatusRefunded
			if err := tx.Save(&payment).Error; err != nil {
				return err
			}
		}
		if err := decrementClientTotalSpent(tx, booking.ClientID, payment.Amount); err != nil {
			return err
		}
		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("cancelling booking: %w", err)
	}

	settings, settingsErr := GetPlatformSettings()
	currency := "EUR"
	if settingsErr == nil && strings.TrimSpace(settings.Currency) != "" {
		currency = strings.ToUpper(settings.Currency)
	}
	body := fmt.Sprintf("Your booking was successfully cancelled. A refund of %d %s has been initiated to your original payment method. Your bank may take several business days to post it.", refund.Amount, currency)
	if refund.Amount == 0 {
		body = fmt.Sprintf("Your booking was successfully cancelled. No refund is due because the cancellation fee was %d %s.", refund.FeeDeducted, currency)
	}
	if err := DispatchNotification(DispatchParams{
		UserID:    clientID.String(),
		EventType: models.EventBookingCancelled,
		Title:     "Booking cancelled",
		Body:      body,
		Data: map[string]interface{}{
			"booking_id":    bookingID.String(),
			"refund_id":     refund.ID.String(),
			"refund_amount": refund.Amount,
			"fee_deducted":  refund.FeeDeducted,
			"currency":      currency,
			"refund_status": refund.Status,
		},
	}, nil); err != nil {
		log.Printf("[booking_cancel] cancellation notification failed for booking=%s: %v", bookingID, err)
	}
	return refund, nil
}

func bookingStatusAfterReview(status string) (string, bool) {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case string(dto.BookingStatusReviewing), string(dto.BookingStatusReviewed):
		return string(dto.BookingStatusCompleted), true
	default:
		return "", false
	}
}

func ReviewBooking(clientID, bookingID uuid.UUID, req dto.ReviewBookingRequest) (*models.Review, error) {
	booking, err := getBookingForClient(clientID, bookingID)
	if err != nil {
		return nil, err
	}

	nextStatus, ok := bookingStatusAfterReview(booking.Status)
	if !ok {
		return nil, errors.New("booking can only be reviewed after completion")
	}

	if booking.CleanerID == nil {
		return nil, errors.New("this booking has no assigned cleaner to review")
	}
	if req.Rating < 1 || req.Rating > 5 {
		return nil, errors.New("rating must be between 1 and 5")
	}

	var existing models.Review
	if err := database.DB.Where("booking_id = ?", booking.ID).First(&existing).Error; err == nil {
		return nil, errors.New("booking has already been reviewed")
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	cleanerID := *booking.CleanerID
	review := &models.Review{
		BookingID: booking.ID,
		ClientID:  clientID,
		CleanerID: cleanerID,
		Rating:    req.Rating,
		Comment:   req.Comment,
	}

	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(review).Error; err != nil {
			return err
		}
		if err := TransitionBookingStatus(tx, booking, nextStatus, "booking reviewed", "client"); err != nil {
			return err
		}
		if err := syncCleanerMetricsTx(tx, cleanerID); err != nil {
			return fmt.Errorf("syncing cleaner metrics: %w", err)
		}

		// Recompute this cleaner's average rating from every review they've
		// ever received — the field several other systems already depend
		// on (matching engine ranking, tier upgrade eligibility, admin
		// dashboards) but that was never actually being written to.
		var avgRating float64
		if err := tx.Model(&models.Review{}).
			Where("cleaner_id = ?", cleanerID).
			Select("COALESCE(AVG(rating), 0)").
			Scan(&avgRating).Error; err != nil {
			return fmt.Errorf("recomputing average rating: %w", err)
		}
		if err := tx.Model(&models.CleanerProfile{}).
			Where("user_id = ?", cleanerID).
			UpdateColumn("average_rating", avgRating).Error; err != nil {
			return fmt.Errorf("saving average rating: %w", err)
		}

		// If this was an occurrence of a recurring series, this cleaner
		// becomes the series' preferred cleaner for future occurrences
		// (see recurring_autofund_scheduler.go) — they did the work and
		// earned the client's trust, so future auto-funded occurrences
		// route straight to them instead of the open matching pool.
		if booking.RecurringSeriesID != nil {
			if err := tx.Model(&models.RecurringSeries{}).
				Where("id = ?", *booking.RecurringSeriesID).
				UpdateColumn("preferred_cleaner_id", cleanerID).Error; err != nil {
				return fmt.Errorf("setting preferred cleaner: %w", err)
			}
		}

		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("reviewing booking: %w", err)
	}

	_ = DispatchNotification(DispatchParams{
		UserID:    cleanerID.String(),
		EventType: models.EventAdminMessage,
		Title:     "New review received",
		Body:      fmt.Sprintf("You received a %d-star review.", req.Rating),
		Data: map[string]interface{}{
			"booking_id": booking.ID,
			"rating":     req.Rating,
		},
	}, nil)

	return review, nil
}

func GetBookingJobProgress(clientID, bookingID uuid.UUID) (*dto.BookingJobProgressResponse, error) {
	booking, err := getBookingForClient(clientID, bookingID)
	if err != nil {
		return nil, err
	}

	var service models.Service
	if err := database.DB.First(&service, "id = ?", booking.ServiceID).Error; err != nil {
		return nil, fmt.Errorf("loading service: %w", err)
	}

	extras, err := getBookingExtraSummaries(booking.ID)
	if err != nil {
		return nil, fmt.Errorf("loading extras: %w", err)
	}

	checklistRaw, err := getJobChecklist(booking.ID, service.Name, extras)
	if err != nil {
		return nil, fmt.Errorf("loading checklist: %w", err)
	}

	photosRaw, err := getJobPhotos(booking.ID)
	if err != nil {
		return nil, fmt.Errorf("loading photos: %w", err)
	}

	checklist := make([]dto.JobProgressTask, 0, len(checklistRaw))
	for _, item := range checklistRaw {
		task := dto.JobProgressTask{
			ID:       fmt.Sprintf("%v", item["item_key"]),
			Label:    fmt.Sprintf("%v", item["label"]),
			Done:     asBool(item["done"]),
			Approved: asBool(item["approved"]),
			Disputed: asBool(item["disputed"]),
		}
		if reason, ok := item["dispute_reason"].(string); ok && reason != "" {
			task.DisputeReason = &reason
		}
		checklist = append(checklist, task)
	}

	photos := make([]dto.JobProgressPhoto, 0, len(photosRaw))
	for _, p := range photosRaw {
		photo := dto.JobProgressPhoto{
			ID:        fmt.Sprintf("%v", p["id"]),
			FileURL:   fmt.Sprintf("%v", p["file_url"]),
			MediaType: fmt.Sprintf("%v", p["media_type"]),
		}
		if note, ok := p["note"].(*string); ok && note != nil {
			photo.Note = note
		}
		if uploadedAt, ok := p["uploaded_at"].(time.Time); ok {
			photo.UploadedAt = uploadedAt.Format(time.RFC3339)
		}
		photos = append(photos, photo)
	}

	return &dto.BookingJobProgressResponse{
		BookingID:      booking.ID.String(),
		Status:         booking.Status,
		StartTimestamp: booking.ArrivedAt,
		EndTimestamp:   booking.EndedAt,
		Checklist:      checklist,
		Photos:         photos,
	}, nil
}

func asBool(v interface{}) bool {
	b, _ := v.(bool)
	return b
}

func DisputeBookingTask(clientID, bookingID uuid.UUID, itemKey, reason string) (*dto.BookingJobProgressResponse, error) {
	booking, err := getBookingForClient(clientID, bookingID)
	if err != nil {
		return nil, err
	}
	if booking.Status != string(dto.BookingStatusReviewing) {
		return nil, errors.New("booking is not awaiting review")
	}

	err = database.DB.Transaction(func(tx *gorm.DB) error {
		now := time.Now()
		res := tx.Model(&models.JobProgressItem{}).
			Where("booking_id = ? AND item_key = ?", booking.ID, itemKey).
			Updates(map[string]interface{}{
				"completed":      false,
				"approved":       false,
				"disputed":       true,
				"dispute_reason": reason,
				"disputed_at":    now,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errors.New("task not found for this booking")
		}

		// A disputed booking is active again. Remove the previous completion
		// boundary so every client/cleaner response reports a live duration
		// until the cleaner successfully completes the corrected work.
		booking.EndedAt = nil
		if err := TransitionBookingStatus(tx, booking, string(dto.BookingStatusDisputed), "client flagged a task for review", "client"); err != nil {
			return err
		}

		if booking.CleanerID != nil {
			if err := DispatchNotification(DispatchParams{
				UserID:    booking.CleanerID.String(),
				EventType: "job.task_disputed",
				Title:     "A task needs another look",
				Body:      fmt.Sprintf("Your client asked for one more pass: \"%s\". Fix it up and mark it done again whenever you're ready.", reason),
				Data: map[string]interface{}{
					"booking_id": booking.ID.String(),
					"item_key":   itemKey,
					"reason":     reason,
				},
			}, tx); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("disputing task: %w", err)
	}

	return GetBookingJobProgress(clientID, bookingID)
}

// ApproveBookingCompletion finalizes a booking after client review: it captures the
// held payment (moving cleaner earnings from pending -> available balance) and
// transitions the booking to REVIEWED. This is the only path that captures a payment,
// so it must be strict about starting state and must run as a single locked transaction
// to prevent double-capture from concurrent or duplicate requests.
func ApproveBookingCompletion(clientID, bookingID uuid.UUID) error {
	return database.DB.Transaction(func(tx *gorm.DB) error {
		// Lock the booking row for the duration of this transaction so a concurrent
		// duplicate request (double-tap, retry, replay) cannot race past the status check.
		var booking models.Booking
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND client_id = ?", bookingID, clientID).
			First(&booking).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("booking not found")
			}
			return err
		}

		if booking.Status != string(dto.BookingStatusReviewing) {
			return errors.New("booking is not awaiting review")
		}

		if booking.PaymentID == nil {
			return errors.New("booking has no associated payment")
		}

		// Lock the payment row too — this is the row that actually gets captured.
		var payment models.Payment
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND booking_id = ?", *booking.PaymentID, booking.ID).
			First(&payment).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("payment not found for booking")
			}
			return err
		}

		// Guard against double-capture: only a payment that is currently HELD may be
		// captured here. If it's already captured, refunded, or failed, refuse rather
		// than silently re-processing money that's already been accounted for.
		if payment.Status != PaymentStatusHeld {
			return fmt.Errorf("payment is not in a capturable state (current: %s)", payment.Status)
		}

		if payment.ClientID != clientID {
			return errors.New("payment does not belong to this client")
		}

		if payment.Amount != booking.TotalPrice {
			// Defensive integrity check: the captured amount must match what the
			// booking was actually priced at. A mismatch here indicates data
			// corruption or tampering and must hard-fail rather than proceed.
			return errors.New("payment amount does not match booking total; refusing to capture")
		}

		payment.Status = PaymentStatusCaptured
		if err := tx.Save(&payment).Error; err != nil {
			return fmt.Errorf("capturing payment: %w", err)
		}

		// Lock in the commission split for this booking, permanently, right
		// now — using the cleaner's commission rate as of THIS instant. See
		// the field comments on models.Booking for why this must never be
		// recomputed later from a possibly-different current rate.
		if booking.CleanerID != nil {
			rate := GetCommissionRate(booking.CleanerID.String(), tx)
			commission := int64(float64(booking.TotalPrice) * rate)
			booking.PlatformCommissionAmount = commission
			booking.CleanerNetAmount = booking.TotalPrice - commission
		}

		if err := TransitionBookingStatus(tx, &booking, string(dto.BookingStatusReviewed), "client approved completed work", "client"); err != nil {
			return err
		}
		if booking.CleanerID != nil {
			if err := syncCleanerMetricsTx(tx, *booking.CleanerID); err != nil {
				return fmt.Errorf("syncing cleaner metrics: %w", err)
			}
		}

		return nil
	})
}
