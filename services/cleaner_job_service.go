package services

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const highPayThresholdCents = int64(10000)

var (
	ErrJobUnavailable   = errors.New("job no longer available")
	ErrJobTaken         = errors.New("job was just taken by another cleaner")
	ErrInvalidJobState  = errors.New("invalid job state for this action")
	ErrTooEarlyToArrive = errors.New("cannot mark arrived before the scheduled date")
	ErrAwaitingPayment  = errors.New("awaiting payment for this occurrence")
)

type AvailableJobsQuery struct {
	Page          int
	Limit         int
	MaxDistanceKm float64
	DistanceKm    float64
	RadiusKm      float64
	Today         bool
	HighPay       bool
	Service       string
	Category      string
	Keyword       string
	Lat           float64
	Lng           float64
}

func (q *AvailableJobsQuery) normalize() {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.Limit < 1 {
		q.Limit = 20
	}
	if q.Limit > 100 {
		q.Limit = 100
	}
	if q.MaxDistanceKm <= 0 {
		if q.DistanceKm > 0 {
			q.MaxDistanceKm = q.DistanceKm
		} else if q.RadiusKm > 0 {
			q.MaxDistanceKm = q.RadiusKm
		} else {
			q.MaxDistanceKm = 0
		}
	}
}

func buildFilterTerms(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\t'
	})
	terms := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		trimmed = strings.ToLower(trimmed)
		trimmed = strings.ReplaceAll(trimmed, "_", " ")
		trimmed = strings.Join(strings.Fields(trimmed), " ")
		if trimmed != "" {
			terms = append(terms, trimmed)
		}
	}
	return terms
}

type ChecklistItem struct {
	ID       string
	Label    string
	ItemType string
	Done     bool
	Approved bool
}

func canCompleteJobFromStatus(status string) bool {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "ON_THE_WAY", "ARRIVED", "IN_PROGRESS", "DISPUTED":
		return true
	default:
		return false
	}
}

func buildChecklistItems(mainServiceName string, extras []map[string]interface{}) []ChecklistItem {
	items := make([]ChecklistItem, 0, 1+len(extras))
	if strings.TrimSpace(mainServiceName) != "" {
		items = append(items, ChecklistItem{ID: "service:main", Label: mainServiceName, ItemType: "service"})
	}
	for _, extra := range extras {
		label := ""
		if name, ok := extra["name"].(string); ok && strings.TrimSpace(name) != "" {
			label = name
		} else if title, ok := extra["title"].(string); ok && strings.TrimSpace(title) != "" {
			label = title
		}
		if label == "" {
			continue
		}
		itemID := "extra:unknown"
		if id, ok := extra["id"].(string); ok && strings.TrimSpace(id) != "" {
			itemID = fmt.Sprintf("extra:%s", id)
		} else if id, ok := extra["id"].(uuid.UUID); ok {
			itemID = fmt.Sprintf("extra:%s", id.String())
		}
		items = append(items, ChecklistItem{ID: itemID, Label: label, ItemType: "extra"})
	}
	return items
}

func getJobChecklist(bookingID uuid.UUID, mainServiceName string, extras []map[string]interface{}) ([]map[string]interface{}, error) {
	defaultItems := buildChecklistItems(mainServiceName, extras)
	if len(defaultItems) == 0 {
		return []map[string]interface{}{}, nil
	}

	var progressItems []models.JobProgressItem
	if err := database.DB.Where("booking_id = ?", bookingID).Find(&progressItems).Error; err != nil {
		return nil, err
	}

	stateByKey := make(map[string]models.JobProgressItem, len(progressItems))
	for _, item := range progressItems {
		stateByKey[item.ItemKey] = item
	}

	checklist := make([]map[string]interface{}, 0, len(defaultItems))
	for _, item := range defaultItems {
		progress, ok := stateByKey[item.ID]
		entry := map[string]interface{}{
			"id":        item.ID,
			"label":     item.Label,
			"done":      ok && progress.Completed,
			"approved":  ok && progress.Approved,
			"item_type": item.ItemType,
			"item_key":  item.ID,
			"disputed":  ok && progress.Disputed,
		}
		if ok && progress.Disputed && progress.DisputeReason != nil {
			entry["dispute_reason"] = *progress.DisputeReason
		}
		checklist = append(checklist, entry)
	}
	return checklist, nil
}

func cleanerAvailabilityAccess(status string, isActive bool) (bool, string) {
	status = strings.ToLower(strings.TrimSpace(status))
	if isActive && status == "approved" {
		return true, ""
	}

	switch status {
	case "", "pending", "pending_review", "under_review":
		return false, "Your cleaner profile is under admin review. Once an admin approves your account, available jobs will appear here."
	case "rejected":
		return false, "Your cleaner profile was rejected by an admin. Please contact support to resolve the issue."
	case "suspended":
		return false, "Your cleaner profile is currently suspended. Please contact support for assistance."
	default:
		return false, "Your cleaner profile is not yet active for job matching."
	}
}

func GetCleanerBooking(bookingID string, cleanerID uuid.UUID, db *gorm.DB) (*models.Booking, error) {
	if db == nil {
		db = database.DB
	}

	bID, err := uuid.Parse(bookingID)
	if err != nil {
		return nil, err
	}

	var booking models.Booking
	if err := db.Where("id = ? AND cleaner_id = ?", bID, cleanerID).First(&booking).Error; err != nil {
		return nil, err
	}
	return &booking, nil
}

func GetAvailableJobs(cleanerID uuid.UUID, query AvailableJobsQuery) (map[string]interface{}, error) {
	query.normalize()
	now := time.Now()

	var cleaner models.CleanerProfile
	if err := database.DB.Where("user_id = ?", cleanerID).First(&cleaner).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return map[string]interface{}{
				"data":        []map[string]interface{}{},
				"page":        query.Page,
				"limit":       query.Limit,
				"total":       0,
				"total_pages": 0,
				"status":      "pending_review",
				"message":     "Your cleaner profile is under admin review. Once an admin approves your account, available jobs will appear here.",
			}, nil
		}
		return nil, err
	}

	allowed, reviewMessage := cleanerAvailabilityAccess(cleaner.Status, cleaner.IsActive)
	if !allowed {
		return map[string]interface{}{
			"data":        []map[string]interface{}{},
			"page":        query.Page,
			"limit":       query.Limit,
			"total":       0,
			"total_pages": 0,
			"status":      "pending_review",
			"message":     reviewMessage,
		}, nil
	}

	locationLat := cleaner.BaseLat
	locationLng := cleaner.BaseLng
	if query.Lat != 0 || query.Lng != 0 {
		locationLat = query.Lat
		locationLng = query.Lng
	}
	if query.MaxDistanceKm > 0 && locationLat == 0 && locationLng == 0 {
		return nil, errors.New("location is required for distance filtering")
	}

	type row struct {
		BookingID          uuid.UUID
		ServiceName        string
		DeutschServiceName *string
		DeutschDescription *string
		ServiceCategory    *string
		Frequency          string
		ScheduledDate      time.Time
		ScheduledTime      string
		City               string
		State              string
		TotalPrice         int64
		AddressLat         float64
		AddressLng         float64
		ExpiresAt          sql.NullTime
		Notes              *string
	}

	var rows []row
	if err := database.DB.Table("booking_notifications").Select(
		"booking_notifications.booking_id, services.name as service_name, services.deutsch_service_name as deutsch_service_name, services.deutsch_description as deutsch_description, services.category as service_category, bookings.frequency, bookings.scheduled_date, bookings.scheduled_time, addresses.city, addresses.state, bookings.total_price, addresses.lat as address_lat, addresses.lng as address_lng, booking_notifications.expires_at, bookings.notes",
	).Joins("JOIN bookings ON bookings.id = booking_notifications.booking_id").
		Joins("JOIN services ON services.id = bookings.service_id").
		Joins("JOIN addresses ON addresses.id = bookings.address_id").
		Where("booking_notifications.cleaner_id = ? AND booking_notifications.status = ? AND booking_notifications.expires_at > ?", cleanerID, "sent", now).
		Order("booking_notifications.expires_at asc").
		Scan(&rows).Error; err != nil {
		return nil, err
	}

	if len(rows) == 0 {
		var fallbackRows []row
		// Do not include PENDING_PAYMENT here — only funded bookings should
		// be visible to cleaners. PAYMENT_HELD and later remain available.
		openStatuses := []string{"PAYMENT_HELD", "MATCHING", "CONFIRMED", "NOTIFIED"}
		if err := database.DB.Table("bookings").Select(
			"bookings.id as booking_id, services.name as service_name, services.deutsch_service_name as deutsch_service_name, services.deutsch_description as deutsch_description, services.category as service_category, bookings.frequency, bookings.scheduled_date, bookings.scheduled_time, addresses.city, addresses.state, bookings.total_price, addresses.lat as address_lat, addresses.lng as address_lng, NULL as expires_at, bookings.notes",
		).Joins("JOIN services ON services.id = bookings.service_id").
			Joins("JOIN addresses ON addresses.id = bookings.address_id").
			Where("bookings.cleaner_id IS NULL").
			Where("bookings.status IN ?", openStatuses).
			// compare using date-only to avoid excluding same-day bookings due to time component
			Where("bookings.scheduled_date >= ?", now.AddDate(0, 0, -1).Format("2006-01-02")).
			Order("bookings.scheduled_date asc, bookings.scheduled_time asc").
			Scan(&fallbackRows).Error; err != nil {
			return nil, err
		}
		rows = append(rows, fallbackRows...)
	}

	serviceTerms := buildFilterTerms(query.Service)
	categoryTerms := buildFilterTerms(query.Category)
	keywordTerms := buildFilterTerms(query.Keyword)
	filterTerms := append(append(serviceTerms, categoryTerms...), keywordTerms...)

	filtered := make([]map[string]interface{}, 0, len(rows))
	for _, r := range rows {
		if query.Today {
			startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
			endOfDay := startOfDay.Add(24 * time.Hour)
			if r.ScheduledDate.Before(startOfDay) || !r.ScheduledDate.Before(endOfDay) {
				continue
			}
		}

		if query.HighPay && r.TotalPrice < highPayThresholdCents {
			continue
		}

		if len(filterTerms) > 0 {
			matched := false
			for _, term := range filterTerms {
				serviceText := strings.ToLower(r.ServiceName)
				categoryText := ""
				if r.ServiceCategory != nil {
					categoryText = strings.ToLower(*r.ServiceCategory)
				}
				noteText := ""
				if r.Notes != nil {
					noteText = strings.ToLower(*r.Notes)
				}
				if strings.Contains(serviceText, term) || strings.Contains(categoryText, term) || strings.Contains(noteText, term) {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}

		distance := 0.0
		if locationLat != 0 || locationLng != 0 {
			distance = utils.HaversineDistance(locationLat, locationLng, r.AddressLat, r.AddressLng)
		}
		if query.MaxDistanceKm > 0 && distance > query.MaxDistanceKm {
			continue
		}

		timeRemaining := 0
		if r.ExpiresAt.Valid {
			timeRemaining = int(r.ExpiresAt.Time.Sub(now).Seconds())
			if timeRemaining < 0 {
				timeRemaining = 0
			}
		}
		filtered = append(filtered, map[string]interface{}{
			"booking_id":                  r.BookingID,
			"service_name":                r.ServiceName,
			"deutsch_service_name":        r.DeutschServiceName,
			"deutsch_service_description": r.DeutschDescription,
			"service_category":            r.ServiceCategory,
			"frequency":                   r.Frequency,
			"scheduled_date":              r.ScheduledDate,
			"scheduled_time":              r.ScheduledTime,
			"approximate_area":            fmt.Sprintf("%s, %s", r.City, r.State),
			"total_price":                 r.TotalPrice,
			"distance_km":                 distance,
			"time_remaining_secs":         timeRemaining,
			"expires_at": func() interface{} {
				if r.ExpiresAt.Valid {
					return r.ExpiresAt.Time
				}
				return nil
			}(),
			"notes": r.Notes,
		})
	}

	total := len(filtered)
	if query.Page > 1 {
		start := (query.Page - 1) * query.Limit
		if start >= total {
			filtered = []map[string]interface{}{}
		} else {
			end := start + query.Limit
			if end > total {
				end = total
			}
			filtered = filtered[start:end]
		}
	} else {
		if query.Limit < len(filtered) {
			filtered = filtered[:query.Limit]
		}
	}

	return map[string]interface{}{
		"data":        filtered,
		"page":        query.Page,
		"limit":       query.Limit,
		"total":       total,
		"total_pages": (total + query.Limit - 1) / query.Limit,
	}, nil
}

func GetAvailableJobDetail(bookingID string, cleanerID uuid.UUID) (map[string]interface{}, error) {
	bID, err := uuid.Parse(bookingID)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	var notif models.BookingNotification
	notifErr := database.DB.Where("booking_id = ? AND cleaner_id = ? AND status = ? AND expires_at > ?", bID, cleanerID, "sent", now).First(&notif).Error
	if notifErr != nil && !errors.Is(notifErr, gorm.ErrRecordNotFound) {
		return nil, notifErr
	}

	if errors.Is(notifErr, gorm.ErrRecordNotFound) {
		// fallback: allow showing details when booking is still open and unassigned
		var bcheck models.Booking
		// Exclude PENDING_PAYMENT so cleaners cannot view unpaid bookings.
		openStatuses := []string{"PAYMENT_HELD", "MATCHING", "CONFIRMED", "NOTIFIED"}
		if err := database.DB.First(&bcheck, "id = ? AND cleaner_id IS NULL AND status IN ?", bID, openStatuses).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, ErrJobUnavailable
			}
			return nil, err
		}
		// continue to load full booking detail below
	}

	var booking models.Booking
	if err := database.DB.Preload("BookingExtras").First(&booking, "id = ?", bID).Error; err != nil {
		return nil, err
	}

	var service models.Service
	if err := database.DB.First(&service, "id = ?", booking.ServiceID).Error; err != nil {
		return nil, err
	}

	var address models.Address
	if err := database.DB.First(&address, "id = ?", booking.AddressID).Error; err != nil {
		return nil, err
	}

	extras, err := getBookingExtraSummaries(booking.ID)
	if err != nil {
		return nil, err
	}

	// compute platform amount and cleaner earnings using commission settings
	var rate float64
	if booking.CleanerID != nil {
		rate = GetCommissionRate(booking.CleanerID.String(), nil)
	} else {
		rate = GetCommissionRate("", nil)
	}
	platformAmount := int64(float64(booking.TotalPrice) * rate)
	whatYouGet := booking.TotalPrice - platformAmount
	earnings := whatYouGet
	customDates, _ := parseBookingCustomDates(booking.CustomDates)
	customDateStatuses := []dto.CustomDateStatus{}
	customDateOccurrences := []map[string]interface{}{}
	if booking.Frequency == "custom" {
		var customGroup []models.Booking
		if err := database.DB.Where("client_id = ? AND service_id = ? AND address_id = ? AND frequency = ? AND custom_dates = ?", booking.ClientID, booking.ServiceID, booking.AddressID, booking.Frequency, booking.CustomDates).Order("scheduled_date asc").Find(&customGroup).Error; err == nil && len(customGroup) > 0 {
			customDateStatuses = buildCustomDateStatuses(customGroup)
			for _, item := range customDateStatuses {
				customDateOccurrences = append(customDateOccurrences, map[string]interface{}{
					"booking_id":     item.BookingID,
					"date":           item.Date,
					"scheduled_date": item.Date,
					"status":         item.Status,
					"display_status": item.DisplayStatus,
					"paid":           item.Paid,
				})
			}
		}
	}
	return map[string]interface{}{
		"booking_id":                  booking.ID,
		"service_name":                service.Name,
		"deutsch_service_name":        service.DeutschServiceName,
		"deutsch_service_description": service.DeutschDescription,
		"service_description":         service.Description,
		"frequency":                   booking.Frequency,
		"scheduled_date":              booking.ScheduledDate,
		"scheduled_time":              booking.ScheduledTime,
		"status":                      booking.Status,
		"custom_dates":                customDates,
		"custom_date_statuses":        customDateStatuses,
		"custom_date_occurrences":     customDateOccurrences,
		"estimated_earnings":          earnings,
		"what_you_get":                whatYouGet,
		"platform_amount":             platformAmount,
		"platform_percentage":         int(math.Round(rate * 100)),
		"address": map[string]interface{}{
			"label":         address.Label,
			"address_line1": address.AddressLine1,
			"address_line2": address.AddressLine2,
			"city":          address.City,
			"state":         address.State,
			"postal_code":   address.PostalCode,
			"country":       address.Country,
		},
		"extras":               extras,
		"notes":                booking.Notes,
		"bring_own_supplies":   booking.BringOwnSupplies,
		"session_hours":        booking.SessionHours,
		"preferred_start_time": booking.ScheduledTime,
	}, nil
}

func AcceptJob(bookingID string, cleanerID uuid.UUID) (map[string]interface{}, error) {
	// :id is booking_id, not notification_id.
	bID, err := uuid.Parse(bookingID)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	var notif models.BookingNotification
	notifErr := database.DB.Where("booking_id = ? AND cleaner_id = ? AND status = ? AND expires_at > ?", bID, cleanerID, "sent", now).First(&notif).Error
	if notifErr != nil && !errors.Is(notifErr, gorm.ErrRecordNotFound) {
		return nil, notifErr
	}

	// If a notification exists use the usual claiming path which expects a NOTIFIED booking status.
	if !errors.Is(notifErr, gorm.ErrRecordNotFound) {
		claimed, err := ClaimBooking(bookingID, cleanerID.String())
		if err != nil {
			return nil, err
		}
		if !claimed {
			return nil, ErrJobTaken
		}
	} else {
		// Fallback: no notification row exists; attempt to claim the booking directly
		cID := cleanerID
		success := false
		err := database.DB.Transaction(func(tx *gorm.DB) error {
			var booking models.Booking
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&booking, "id = ?", bID).Error; err != nil {
				return err
			}

			// only allow claiming if unassigned and in an open status
			// do not allow claiming bookings that are only awaiting client payment
			openStatuses := []string{"PAYMENT_HELD", "MATCHING", "CONFIRMED", "NOTIFIED"}
			canClaim := booking.CleanerID == nil
			statusOk := false
			for _, s := range openStatuses {
				if booking.Status == s {
					statusOk = true
					break
				}
			}
			if !canClaim || !statusOk {
				success = false
				return nil
			}

			// assign cleaner and transition to CONFIRMED if not already
			booking.CleanerID = &cID
			if err := tx.Save(&booking).Error; err != nil {
				return err
			}
			if booking.Status != "CONFIRMED" {
				if err := TransitionBookingStatus(tx, &booking, "CONFIRMED", "cleaner accepted", "cleaner"); err != nil {
					return err
				}
			}

			// update any existing notifications for this booking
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
		if err != nil {
			return nil, err
		}
		if !success {
			return nil, ErrJobUnavailable
		}
	}

	if err := updateCleanerResponseRate(cleanerID, true); err != nil {
		log.Printf("warning: failed to update response rate after accept: %v", err)
	}

	var booking models.Booking
	if err := database.DB.First(&booking, "id = ?", bID).Error; err == nil {
		if booking.ClientID != uuid.Nil {
			if err := DispatchNotification(DispatchParams{
				UserID:    booking.ClientID.String(),
				EventType: models.EventJobAcceptedConfirmed,
				Title:     "Cleaner accepted your booking",
				Body:      "A cleaner has accepted your booking request.",
				Data: map[string]interface{}{
					"booking_id": booking.ID.String(),
				},
			}, database.DB); err != nil {
				log.Printf("[booking] failed to dispatch accept notification for booking=%s: %v", booking.ID, err)
			}
		}
	}

	return GetCleanerJobDetail(bookingID, cleanerID)
}

func DeclineJob(bookingID string, cleanerID uuid.UUID) error {
	bID, err := uuid.Parse(bookingID)
	if err != nil {
		return err
	}

	err = database.DB.Transaction(func(tx *gorm.DB) error {
		now := time.Now()
		var notif models.BookingNotification
		if err := tx.Where("booking_id = ? AND cleaner_id = ? AND status = ? AND expires_at > ?", bID, cleanerID, "sent", now).First(&notif).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrJobUnavailable
			}
			return err
		}

		if err := tx.Model(&notif).Updates(map[string]interface{}{"status": "declined", "responded_at": now}).Error; err != nil {
			return err
		}

		if err := updateCleanerResponseRateTx(tx, cleanerID, false); err != nil {
			return err
		}

		// do not change booking status; matching sweep handles re-triggering later.
		return nil
	})
	return err
}

func ListCleanerJobs(cleanerID uuid.UUID, tab string, page int) (map[string]interface{}, error) {
	if page < 1 {
		page = 1
	}
	const completedLimit = 20
	result := map[string]interface{}{}

	if tab == "" || tab == "upcoming" {
		upcoming, err := queryJobSummaries(cleanerID, []string{"CONFIRMED"}, false)
		if err != nil {
			return nil, err
		}
		result["upcoming"] = upcoming
	}
	if tab == "" || tab == "active" {
		active, err := queryJobSummaries(cleanerID, []string{"ON_THE_WAY", "IN_PROGRESS", "REVIEWING", "DISPUTED"}, true)
		if err != nil {
			return nil, err
		}
		result["active"] = active
	}
	if tab == "" || tab == "completed" {
		completed, total, err := queryCompletedJobs(cleanerID, page, completedLimit)
		if err != nil {
			return nil, err
		}
		result["completed"] = map[string]interface{}{
			"data":        completed,
			"page":        page,
			"limit":       completedLimit,
			"total":       total,
			"total_pages": int((total + completedLimit - 1) / completedLimit),
		}
	}
	return result, nil
}

func GetCleanerJobDetail(bookingID string, cleanerID uuid.UUID) (map[string]interface{}, error) {
	booking, err := GetCleanerBooking(bookingID, cleanerID, nil)
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(booking.Frequency, "custom") {
		var customGroup []models.Booking
		if err := database.DB.Where("client_id = ? AND service_id = ? AND address_id = ? AND frequency = ? AND custom_dates = ?", booking.ClientID, booking.ServiceID, booking.AddressID, booking.Frequency, booking.CustomDates).Order("scheduled_date asc").Find(&customGroup).Error; err == nil && len(customGroup) > 0 {
			grouped := collapseCustomBookingRows(customGroup)
			if len(grouped) > 0 {
				booking = &grouped[0]
			}
		}
	}

	var service models.Service
	if err := database.DB.First(&service, "id = ?", booking.ServiceID).Error; err != nil {
		return nil, err
	}

	var address models.Address
	if err := database.DB.First(&address, "id = ?", booking.AddressID).Error; err != nil {
		return nil, err
	}

	extras, err := getBookingExtraSummaries(booking.ID)
	if err != nil {
		return nil, err
	}

	photos, err := getJobPhotos(booking.ID)
	if err != nil {
		return nil, err
	}

	checklist, err := getJobChecklist(booking.ID, service.Name, extras)
	if err != nil {
		return nil, err
	}

	// The cleaner should be able to see who they're cleaning for — name
	// and photo only, never contact details (those stay behind the chat
	// system once matched).
	var client models.User
	clientInfo := map[string]interface{}{"full_name": "Client", "profile_photo_url": nil}
	if err := database.DB.Select("id", "full_name").First(&client, "id = ?", booking.ClientID).Error; err == nil {
		clientInfo["full_name"] = client.FullName
		var clientProfile models.ClientProfile
		if err := database.DB.Select("profile_photo_url").Where("user_id = ?", booking.ClientID).First(&clientProfile).Error; err == nil {
			clientInfo["profile_photo_url"] = clientProfile.ProfilePhotoURL
		}
	}

	// Determine commission rate dynamically using cleaner commission rules / platform settings
	var rate float64
	if booking.CleanerID != nil {
		rate = GetCommissionRate(booking.CleanerID.String(), nil)
	} else {
		rate = GetCommissionRate("", nil)
	}
	platformAmount := int64(float64(booking.TotalPrice) * rate)
	whatYouGet := booking.TotalPrice - platformAmount
	estimatedEarnings := whatYouGet

	customDates, _ := parseBookingCustomDates(booking.CustomDates)
	var customDateStatuses []dto.CustomDateStatus
	var customDateOccurrences []map[string]interface{}
	if booking.Frequency == "custom" {
		var customGroup []models.Booking
		if err := database.DB.Where("client_id = ? AND service_id = ? AND address_id = ? AND frequency = ? AND custom_dates = ?", booking.ClientID, booking.ServiceID, booking.AddressID, booking.Frequency, booking.CustomDates).Order("scheduled_date asc").Find(&customGroup).Error; err == nil && len(customGroup) > 0 {
			customDateStatuses = buildCustomDateStatuses(customGroup)
			for _, item := range customDateStatuses {
				customDateOccurrences = append(customDateOccurrences, map[string]interface{}{
					"booking_id":     item.BookingID,
					"date":           item.Date,
					"scheduled_date": item.Date,
					"status":         item.Status,
					"display_status": item.DisplayStatus,
					"paid":           item.Paid,
				})
			}
		}
	}
	return map[string]interface{}{
		"booking_id":          booking.ID,
		"recurring_series_id": booking.RecurringSeriesID,
		"client":              clientInfo,
		"service": map[string]interface{}{
			"name":        service.Name,
			"description": service.Description,
		},
		"address": map[string]interface{}{
			"label":         address.Label,
			"address_line1": address.AddressLine1,
			"address_line2": address.AddressLine2,
			"city":          address.City,
			"state":         address.State,
			"postal_code":   address.PostalCode,
			"country":       address.Country,
		},
		"scheduled_date":          booking.ScheduledDate,
		"scheduled_time":          booking.ScheduledTime,
		"frequency":               booking.Frequency,
		"custom_dates":            customDates,
		"custom_date_statuses":    customDateStatuses,
		"custom_date_occurrences": customDateOccurrences,
		"status":                  booking.Status,
		"notes":                   booking.Notes,
		"extras":                  extras,
		"photos":                  photos,
		"checklist":               checklist,
		"arrival_timestamp":       booking.ArrivedAt,
		"start_timestamp":         booking.ArrivedAt,
		"end_timestamp":           booking.EndedAt,
		"total_price":             booking.TotalPrice,
		"estimated_earnings":      estimatedEarnings,
		"what_you_get":            whatYouGet,
		"platform_amount":         platformAmount,
		"platform_percentage":     int(math.Round(rate * 100)),
		"bring_own_supplies":      booking.BringOwnSupplies,
		"session_hours":           booking.SessionHours,
		"preferred_start_time":    booking.ScheduledTime,
	}, nil
}

// GetCleanerRecurringTimeline returns every occurrence (past and upcoming)
// of a recurring series, each tagged with a plain display_status so the app
// can render a clean history: "done" for completed ones, "awaiting_payment"
// for a generated-but-unpaid slot, "booked"/"active" once funded. A cleaner
// can view this once they've completed at least one occurrence of the
// series, or if they're currently its preferred cleaner.
func GetCleanerRecurringTimeline(seriesID string, cleanerID uuid.UUID) (map[string]interface{}, error) {
	sID, err := uuid.Parse(seriesID)
	if err != nil {
		return nil, errors.New("invalid series id")
	}

	var series models.RecurringSeries
	if err := database.DB.First(&series, "id = ?", sID).Error; err != nil {
		return nil, errors.New("recurring series not found")
	}

	var everWorkedCount int64
	if err := database.DB.Model(&models.Booking{}).
		Where("recurring_series_id = ? AND cleaner_id = ?", sID, cleanerID).
		Count(&everWorkedCount).Error; err != nil {
		return nil, err
	}
	isPreferred := series.PreferredCleanerID != nil && *series.PreferredCleanerID == cleanerID
	if everWorkedCount == 0 && !isPreferred {
		return nil, errors.New("you don't have access to this recurring series")
	}

	var bookings []models.Booking
	if err := database.DB.Where("recurring_series_id = ?", sID).
		Order("scheduled_date asc, scheduled_time asc").
		Find(&bookings).Error; err != nil {
		return nil, err
	}

	occurrences := make([]map[string]interface{}, 0, len(bookings))
	for _, b := range bookings {
		assignedToMe := b.CleanerID != nil && *b.CleanerID == cleanerID
		occurrences = append(occurrences, map[string]interface{}{
			"booking_id":     b.ID,
			"scheduled_date": b.ScheduledDate.Format("2006-01-02"),
			"scheduled_time": b.ScheduledTime,
			"status":         b.Status,
			"display_status": recurringOccurrenceDisplayStatus(b.Status),
			"total_price":    b.TotalPrice,
			"assigned_to_me": assignedToMe,
		})
	}

	return map[string]interface{}{
		"series_id":       series.ID,
		"frequency":       series.Frequency,
		"preferred_time":  series.PreferredTime,
		"series_status":   series.Status,
		"is_my_preferred": isPreferred,
		"occurrences":     occurrences,
	}, nil
}

// recurringOccurrenceDisplayStatus maps a booking's real (many-valued)
// status onto a small, stable set of display states for the recurring
// timeline UI — deliberately optimistic/neutral wording for not-yet-funded
// slots ("awaiting payment") rather than anything alarming, since it's
// completely normal for the next occurrence to sit unfunded for a while.
func bookingOccurrencePaidState(status string, paymentID *uuid.UUID) bool {
	if paymentID != nil {
		return true
	}

	switch strings.ToUpper(strings.TrimSpace(status)) {
	case string(dto.BookingStatusPaymentHeld), string(dto.BookingStatusMatching), string(dto.BookingStatusNotified), string(dto.BookingStatusConfirmed), string(dto.BookingStatusOnTheWay), string(dto.BookingStatusInProgress), string(dto.BookingStatusReviewing), string(dto.BookingStatusDisputed), string(dto.BookingStatusCompleted), string(dto.BookingStatusReviewed):
		return true
	default:
		return false
	}
}

func buildCustomDateStatuses(bookings []models.Booking) []dto.CustomDateStatus {
	statuses := make([]dto.CustomDateStatus, 0, len(bookings))
	for _, b := range bookings {
		statuses = append(statuses, dto.CustomDateStatus{
			BookingID:     b.ID.String(),
			Date:          b.ScheduledDate.Format("2006-01-02"),
			Status:        b.Status,
			DisplayStatus: recurringOccurrenceDisplayStatus(b.Status),
			Paid:          bookingOccurrencePaidState(b.Status, b.PaymentID),
		})
	}
	return statuses
}

func recurringOccurrenceDisplayStatus(status string) string {
	switch status {
	case string(dto.BookingStatusCompleted), string(dto.BookingStatusReviewed):
		return "done"
	case string(dto.BookingStatusDraft), string(dto.BookingStatusPendingPayment):
		return "awaiting_payment"
	case string(dto.BookingStatusPaymentHeld), string(dto.BookingStatusMatching), string(dto.BookingStatusNotified):
		return "booked"
	case string(dto.BookingStatusConfirmed), string(dto.BookingStatusOnTheWay), string(dto.BookingStatusInProgress), string(dto.BookingStatusReviewing), string(dto.BookingStatusDisputed):
		return "active"
	case string(dto.BookingStatusCancelledFullRefund), string(dto.BookingStatusCancelledWithFee), string(dto.BookingStatusBookingExpired):
		return "cancelled"
	default:
		return strings.ToLower(status)
	}
}

type ChecklistTaskUpdate struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Done     bool   `json:"done"`
	Approved bool   `json:"approved"`
}

func SyncJobChecklistProgress(bookingID string, cleanerID uuid.UUID, tasks []ChecklistTaskUpdate) ([]map[string]interface{}, error) {
	booking, err := GetCleanerBooking(bookingID, cleanerID, nil)
	if err != nil {
		return nil, err
	}
	if booking.Status != "ON_THE_WAY" && booking.Status != "ARRIVED" && booking.Status != "IN_PROGRESS" && booking.Status != "COMPLETED" && booking.Status != "DISPUTED" {
		return nil, ErrInvalidJobState
	}

	err = database.DB.Transaction(func(tx *gorm.DB) error {
		for _, task := range tasks {
			itemKey := strings.TrimSpace(task.ID)
			if itemKey == "" {
				continue
			}
			var item models.JobProgressItem
			err := tx.Where("booking_id = ? AND item_key = ?", booking.ID, itemKey).First(&item).Error
			if err != nil {
				if !errors.Is(err, gorm.ErrRecordNotFound) {
					return err
				}
				item = models.JobProgressItem{
					BookingID: booking.ID,
					CleanerID: cleanerID,
					ItemKey:   itemKey,
					ItemType:  "task",
					Label:     strings.TrimSpace(task.Label),
					Completed: task.Done,
					Approved:  task.Approved,
				}
				if err := tx.Create(&item).Error; err != nil {
					return err
				}
				continue
			}
			item.Label = strings.TrimSpace(task.Label)
			item.Completed = task.Done
			item.Approved = task.Approved
			item.UpdatedAt = time.Now()
			// Fixing a flagged task clears the dispute — the cleaner addressed it.
			if task.Done && item.Disputed {
				item.Disputed = false
				item.DisputeReason = nil
				item.DisputedAt = nil
			}
			if err := tx.Save(&item).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	var service models.Service
	if err := database.DB.First(&service, "id = ?", booking.ServiceID).Error; err != nil {
		return nil, err
	}
	extraSummaries, err := getBookingExtraSummaries(booking.ID)
	if err != nil {
		return nil, err
	}
	return getJobChecklist(booking.ID, service.Name, extraSummaries)
}

func ApproveJobChecklistProgress(bookingID string, cleanerID uuid.UUID) ([]map[string]interface{}, error) {
	booking, err := GetCleanerBooking(bookingID, cleanerID, nil)
	if err != nil {
		return nil, err
	}
	if booking.Status != "ON_THE_WAY" && booking.Status != "ARRIVED" && booking.Status != "IN_PROGRESS" && booking.Status != "COMPLETED" {
		return nil, ErrInvalidJobState
	}

	err = database.DB.Transaction(func(tx *gorm.DB) error {
		var items []models.JobProgressItem
		if err := tx.Where("booking_id = ?", booking.ID).Find(&items).Error; err != nil {
			return err
		}
		for i := range items {
			items[i].Completed = true
			items[i].Approved = true
			items[i].UpdatedAt = time.Now()
			if err := tx.Save(&items[i]).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	var service models.Service
	if err := database.DB.First(&service, "id = ?", booking.ServiceID).Error; err != nil {
		return nil, err
	}
	extraSummaries, err := getBookingExtraSummaries(booking.ID)
	if err != nil {
		return nil, err
	}
	return getJobChecklist(booking.ID, service.Name, extraSummaries)
}

func MarkJobArrived(bookingID string, cleanerID uuid.UUID, occurrenceID *string) (map[string]interface{}, error) {
	// If an occurrence id was provided, operate on that occurrence booking
	targetBookingID := bookingID
	if occurrenceID != nil && strings.TrimSpace(*occurrenceID) != "" {
		targetBookingID = strings.TrimSpace(*occurrenceID)
	}

	booking, err := GetCleanerBooking(targetBookingID, cleanerID, nil)
	if err != nil {
		return nil, err
	}

	// accept CONFIRMED status (just after accepting job) or ON_THE_WAY (already marked arrived but retrying)
	if booking.Status != "CONFIRMED" && booking.Status != "ON_THE_WAY" {
		return nil, ErrInvalidJobState
	}

	// Disallow marking as arrived before the scheduled date.
	now := time.Now()
	scheduledDateStr := booking.ScheduledDate.Format("2006-01-02")
	todayStr := now.Format("2006-01-02")
	if scheduledDateStr != todayStr {
		return nil, ErrTooEarlyToArrive
	}

	// For occurrences that require payment, disallow arrival until paid
	if !bookingOccurrencePaidState(booking.Status, booking.PaymentID) {
		return nil, ErrAwaitingPayment
	}

	alreadyArrived := booking.ArrivedAt != nil
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		now := time.Now()
		if !alreadyArrived {
			booking.ArrivedAt = &now
		}
		if err := tx.Save(booking).Error; err != nil {
			return err
		}
		// transition to ON_THE_WAY to indicate cleaner has arrived/is on the way
		if booking.Status != "ON_THE_WAY" {
			if err := TransitionBookingStatus(tx, booking, "ON_THE_WAY", "cleaner marked arrived", "cleaner"); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	if !alreadyArrived && booking.ClientID != uuid.Nil {
		if err := DispatchNotification(DispatchParams{
			UserID:    booking.ClientID.String(),
			EventType: models.EventCleanerArrived,
			Title:     "Cleaner has arrived",
			Body:      "Your cleaner has arrived at the service location.",
			Data: map[string]interface{}{
				"booking_id": booking.ID.String(),
			},
		}, database.DB); err != nil {
			log.Printf("[booking] failed to dispatch arrived notification for booking=%s: %v", booking.ID, err)
		}
	}

	// Return parent booking detail (use the original bookingID param so the UI
	// refreshes the grouped booking view). If desired, callers can request the
	// occurrence detail separately.
	return GetCleanerJobDetail(bookingID, cleanerID)
}

func StartJob(bookingID string, cleanerID uuid.UUID) (map[string]interface{}, error) {
	booking, err := GetCleanerBooking(bookingID, cleanerID, nil)
	if err != nil {
		return nil, err
	}
	if booking.Status != "ON_THE_WAY" {
		return nil, ErrInvalidJobState
	}

	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if err := TransitionBookingStatus(tx, booking, "IN_PROGRESS", "cleaner started job", "cleaner"); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return GetCleanerJobDetail(bookingID, cleanerID)
}

func CompleteJob(bookingID string, cleanerID uuid.UUID, tasks []ChecklistTaskUpdate) (map[string]interface{}, error) {
	booking, err := GetCleanerBooking(bookingID, cleanerID, nil)
	if err != nil {
		return nil, err
	}
	if !canCompleteJobFromStatus(booking.Status) {
		return nil, ErrInvalidJobState
	}

	wasDisputed := booking.Status == "DISPUTED"
	newlyCompleted := make([]ChecklistTaskUpdate, 0)
	resolvedDisputes := make([]string, 0)

	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if booking.Status != "IN_PROGRESS" {
			if err := TransitionBookingStatus(tx, booking, "IN_PROGRESS", "cleaner resubmitted after review feedback", "cleaner"); err != nil {
				return err
			}
		}

		for _, t := range tasks {
			itemKey := strings.TrimSpace(t.ID)
			if itemKey == "" {
				continue
			}
			var item models.JobProgressItem
			err := tx.Where("booking_id = ? AND item_key = ?", booking.ID, itemKey).First(&item).Error
			if err != nil {
				if !errors.Is(err, gorm.ErrRecordNotFound) {
					return err
				}
				item = models.JobProgressItem{
					BookingID: booking.ID,
					CleanerID: cleanerID,
					ItemKey:   itemKey,
					ItemType:  "task",
					Label:     strings.TrimSpace(t.Label),
					Completed: t.Done,
					Approved:  t.Approved,
				}
				if err := tx.Create(&item).Error; err != nil {
					return err
				}
				if t.Done {
					newlyCompleted = append(newlyCompleted, t)
				}
				continue
			}
			prevCompleted := item.Completed
			wasThisDisputed := item.Disputed
			item.Label = strings.TrimSpace(t.Label)
			item.Completed = t.Done
			item.Approved = t.Approved
			item.UpdatedAt = time.Now()
			if t.Done && item.Disputed {
				item.Disputed = false
				item.DisputeReason = nil
				item.DisputedAt = nil
				resolvedDisputes = append(resolvedDisputes, item.Label)
			}
			if err := tx.Save(&item).Error; err != nil {
				return err
			}
			if !prevCompleted && t.Done {
				newlyCompleted = append(newlyCompleted, t)
			}
			_ = wasThisDisputed
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	var incomplete int64
	if err := database.DB.Model(&models.JobProgressItem{}).
		Where("booking_id = ? AND item_type = ? AND completed = ?", booking.ID, "task", false).
		Count(&incomplete).Error; err != nil {
		return nil, err
	}

	var stillDisputed int64
	if err := database.DB.Model(&models.JobProgressItem{}).
		Where("booking_id = ? AND disputed = ?", booking.ID, true).
		Count(&stillDisputed).Error; err != nil {
		return nil, err
	}

	allDone := incomplete == 0 && stillDisputed == 0

	if allDone {
		err = database.DB.Transaction(func(tx *gorm.DB) error {
			// The end time is server authoritative. Reassign it on every
			// successful resubmission so a client dispute produces the actual
			// duration of the final accepted pass.
			now := time.Now()
			booking.EndedAt = &now
			if err := tx.Save(booking).Error; err != nil {
				return err
			}
			reason := "cleaner marked all tasks completed; awaiting client review"
			if wasDisputed {
				reason = "cleaner resolved flagged tasks; awaiting client re-review"
			}
			return TransitionBookingStatus(tx, booking, string(dto.BookingStatusReviewing), reason, "cleaner")
		})
		if err != nil {
			return nil, err
		}
	}

	if booking.ClientID != uuid.Nil {
		for _, t := range newlyCompleted {
			_ = DispatchNotification(DispatchParams{
				UserID:    booking.ClientID.String(),
				EventType: models.EventJobTaskCompleted,
				Title:     "Task completed",
				Body:      fmt.Sprintf("Cleaner completed: %s", strings.TrimSpace(t.Label)),
				Data: map[string]interface{}{
					"booking_id": booking.ID.String(),
					"task_id":    t.ID,
					"task_label": t.Label,
				},
			}, database.DB)
		}

		if len(resolvedDisputes) > 0 {
			_ = DispatchNotification(DispatchParams{
				UserID:    booking.ClientID.String(),
				EventType: "job.dispute_resolved",
				Title:     "Your cleaner fixed the flagged item(s)",
				Body:      "Please take another look and confirm you're happy with the work.",
				Data: map[string]interface{}{
					"booking_id": booking.ID.String(),
				},
			}, database.DB)
		}

		if allDone && !wasDisputed {
			if err := DispatchNotification(DispatchParams{
				UserID:    booking.ClientID.String(),
				EventType: models.EventJobAllTasksCompleted,
				Title:     "All tasks completed",
				Body:      "All tasks for your booking have been completed. Please review the work.",
				Data: map[string]interface{}{
					"booking_id": booking.ID.String(),
				},
			}, database.DB); err != nil {
				log.Printf("[booking] failed to dispatch all-tasks-completed notification for booking=%s: %v", booking.ID, err)
			}
		}
	}

	return GetCleanerJobDetail(bookingID, cleanerID)
}

func UploadJobPhoto(bookingID string, cleanerID uuid.UUID, fileURL, originalFilename, mediaType, note, storageProvider, publicID string) (map[string]interface{}, error) {
	booking, err := GetCleanerBooking(bookingID, cleanerID, nil)
	if err != nil {
		return nil, err
	}
	if booking.Status != "CONFIRMED" && booking.Status != "ON_THE_WAY" && booking.Status != "ARRIVED" && booking.Status != "IN_PROGRESS" && booking.Status != "COMPLETED" {
		return nil, ErrInvalidJobState
	}

	var count int64
	if err := database.DB.Model(&models.JobPhoto{}).Where("booking_id = ?", booking.ID).Count(&count).Error; err != nil {
		return nil, err
	}
	if count >= 10 {
		return nil, fmt.Errorf("maximum of 10 proof photos already uploaded for this job")
	}

	photo := &models.JobPhoto{
		BookingID:        booking.ID,
		CleanerID:        cleanerID,
		FileURL:          fileURL,
		OriginalFilename: originalFilename,
		MediaType:        strings.TrimSpace(mediaType),
		Note:             nilIfEmpty(note),
		PublicID:         publicID,
		StorageProvider:  strings.TrimSpace(storageProvider),
		UploadedAt:       time.Now(),
	}
	if photo.MediaType == "" {
		photo.MediaType = "job"
	}
	if photo.StorageProvider == "" {
		photo.StorageProvider = "local"
	}
	if err := database.DB.Create(photo).Error; err != nil {
		return nil, err
	}

	return map[string]interface{}{"id": photo.ID, "file_url": photo.FileURL, "media_type": photo.MediaType, "note": photo.Note, "storage_provider": photo.StorageProvider, "public_id": photo.PublicID}, nil
}

func nilIfEmpty(value string) *string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func UpsertCleanerLocation(cleanerID uuid.UUID, lat, lng float64) error {
	// Raw upsert is used here because this is a high-frequency endpoint and we
	// want a lightweight single-statement update rather than fetch-then-save.
	loc := &models.CleanerLocation{
		CleanerID: cleanerID,
		Lat:       lat,
		Lng:       lng,
		UpdatedAt: time.Now(),
	}
	if err := database.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "cleaner_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"lat", "lng", "updated_at"}),
	}).Create(loc).Error; err != nil {
		return err
	}
	return nil
}

func queryJobSummaries(cleanerID uuid.UUID, statuses []string, includeFullAddress bool) ([]map[string]interface{}, error) {
	type row struct {
		BookingID          uuid.UUID
		ServiceID          uuid.UUID
		ClientID           uuid.UUID
		AddressID          uuid.UUID
		RecurringSeriesID  *uuid.UUID
		ServiceName        string
		DeutschServiceName *string
		DeutschDescription *string
		Status             string
		Frequency          string
		CustomDates        string
		TotalPrice         int64
		ScheduledDate      time.Time
		ScheduledTime      string
		City               string
		State              string
		AddressLine1       string
		AddressLine2       string
		PostalCode         string
		Country            string
	}

	query := database.DB.Table("bookings").Select(
		"bookings.id as booking_id, bookings.service_id, bookings.client_id, bookings.address_id, bookings.recurring_series_id as recurring_series_id, services.name as service_name, services.deutsch_service_name as deutsch_service_name, services.deutsch_description as deutsch_description, bookings.status, bookings.frequency, bookings.custom_dates, bookings.total_price, bookings.scheduled_date, bookings.scheduled_time, addresses.city, addresses.state, addresses.address_line1, addresses.address_line2, addresses.postal_code, addresses.country",
	).Joins("JOIN services ON services.id = bookings.service_id").
		Joins("JOIN addresses ON addresses.id = bookings.address_id").
		Where("bookings.cleaner_id = ? AND bookings.status IN ?", cleanerID, statuses).
		Order("bookings.scheduled_date asc, bookings.scheduled_time asc")

	var rows []row
	if err := query.Scan(&rows).Error; err != nil {
		return nil, err
	}

	rawBookings := make([]models.Booking, 0, len(rows))
	for _, r := range rows {
		rawBookings = append(rawBookings, models.Booking{
			ID:                r.BookingID,
			ClientID:          r.ClientID,
			ServiceID:         r.ServiceID,
			AddressID:         r.AddressID,
			RecurringSeriesID: r.RecurringSeriesID,
			Status:            r.Status,
			Frequency:         r.Frequency,
			CustomDates:       r.CustomDates,
			TotalPrice:        r.TotalPrice,
			ScheduledDate:     r.ScheduledDate,
			ScheduledTime:     r.ScheduledTime,
		})
	}
	grouped := collapseRecurringSeriesRows(rawBookings)

	result := make([]map[string]interface{}, 0, len(grouped))
	rowByBookingID := make(map[uuid.UUID]row, len(rows))
	for _, r := range rows {
		rowByBookingID[r.BookingID] = r
	}
	for _, booking := range grouped {
		r, ok := rowByBookingID[booking.ID]
		serviceName := ""
		deutschServiceName := (*string)(nil)
		deutschServiceDescription := (*string)(nil)
		address := map[string]interface{}{"city": "", "state": ""}
		if ok {
			serviceName = r.ServiceName
			deutschServiceName = r.DeutschServiceName
			deutschServiceDescription = r.DeutschDescription
			address = map[string]interface{}{"city": r.City, "state": r.State}
			if includeFullAddress {
				address = map[string]interface{}{
					"address_line1": r.AddressLine1,
					"address_line2": r.AddressLine2,
					"city":          r.City,
					"state":         r.State,
					"postal_code":   r.PostalCode,
					"country":       r.Country,
				}
			}
		}
		customDates, _ := parseBookingCustomDates(booking.CustomDates)
		rate := GetCommissionRate(cleanerID.String(), nil)
		earnings := int64(float64(booking.TotalPrice) * (1 - rate))
		result = append(result, map[string]interface{}{
			"booking_id":                  booking.ID,
			"recurring_series_id":         booking.RecurringSeriesID,
			"service_name":                serviceName,
			"deutsch_service_name":        deutschServiceName,
			"deutsch_service_description": deutschServiceDescription,
			"status":                      booking.Status,
			"frequency":                   booking.Frequency,
			"scheduled_date":              booking.ScheduledDate,
			"scheduled_time":              booking.ScheduledTime,
			"custom_dates":                customDates,
			"address":                     address,
			"earnings":                    earnings,
		})
	}
	return result, nil
}

func queryCompletedJobs(cleanerID uuid.UUID, page, limit int) ([]map[string]interface{}, int64, error) {
	offset := (page - 1) * limit
	type row struct {
		BookingID          uuid.UUID
		ServiceID          uuid.UUID
		ClientID           uuid.UUID
		AddressID          uuid.UUID
		RecurringSeriesID  *uuid.UUID
		ServiceName        string
		DeutschServiceName *string
		DeutschDescription *string
		Status             string
		Frequency          string
		CustomDates        string
		TotalPrice         int64
		ScheduledDate      time.Time
		ScheduledTime      string
		City               string
		State              string
	}

	query := database.DB.Table("bookings").Select(
		"bookings.id as booking_id, bookings.service_id, bookings.client_id, bookings.address_id, bookings.recurring_series_id as recurring_series_id, services.name as service_name, services.deutsch_service_name as deutsch_service_name, services.deutsch_description as deutsch_description, bookings.status, bookings.frequency, bookings.custom_dates, bookings.total_price, bookings.scheduled_date, bookings.scheduled_time, addresses.city, addresses.state",
	).Joins("JOIN services ON services.id = bookings.service_id").
		Joins("JOIN addresses ON addresses.id = bookings.address_id").
		Where("bookings.cleaner_id = ? AND bookings.status IN ?", cleanerID, []string{"COMPLETED", "REVIEWED"}).
		Order("bookings.updated_at desc").
		Offset(offset).Limit(limit)

	var rows []row
	if err := query.Scan(&rows).Error; err != nil {
		return nil, 0, err
	}

	var total int64
	if err := database.DB.Model(&models.Booking{}).Where("cleaner_id = ? AND status IN ?", cleanerID, []string{"COMPLETED", "REVIEWED"}).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	rawBookings := make([]models.Booking, 0, len(rows))
	for _, r := range rows {
		rawBookings = append(rawBookings, models.Booking{
			ID:                r.BookingID,
			ClientID:          r.ClientID,
			ServiceID:         r.ServiceID,
			AddressID:         r.AddressID,
			RecurringSeriesID: r.RecurringSeriesID,
			Status:            r.Status,
			Frequency:         r.Frequency,
			CustomDates:       r.CustomDates,
			TotalPrice:        r.TotalPrice,
			ScheduledDate:     r.ScheduledDate,
			ScheduledTime:     r.ScheduledTime,
		})
	}
	grouped := collapseRecurringSeriesRows(rawBookings)

	result := make([]map[string]interface{}, 0, len(grouped))
	rowByBookingID := make(map[uuid.UUID]row, len(rows))
	for _, r := range rows {
		rowByBookingID[r.BookingID] = r
	}
	for _, booking := range grouped {
		r, ok := rowByBookingID[booking.ID]
		serviceName := ""
		deutschServiceName := (*string)(nil)
		deutschServiceDescription := (*string)(nil)
		address := map[string]interface{}{"city": "", "state": ""}
		if ok {
			serviceName = r.ServiceName
			deutschServiceName = r.DeutschServiceName
			deutschServiceDescription = r.DeutschDescription
			address = map[string]interface{}{"city": r.City, "state": r.State}
		}
		customDates, _ := parseBookingCustomDates(booking.CustomDates)
		rate := GetCommissionRate(cleanerID.String(), nil)
		earnings := int64(float64(booking.TotalPrice) * (1 - rate))
		result = append(result, map[string]interface{}{
			"booking_id":                  booking.ID,
			"recurring_series_id":         booking.RecurringSeriesID,
			"service_name":                serviceName,
			"deutsch_service_name":        deutschServiceName,
			"deutsch_service_description": deutschServiceDescription,
			"status":                      booking.Status,
			"frequency":                   booking.Frequency,
			"scheduled_date":              booking.ScheduledDate,
			"scheduled_time":              booking.ScheduledTime,
			"custom_dates":                customDates,
			"address":                     address,
			"earnings":                    earnings,
		})
	}
	return result, total, nil
}

func getBookingExtraSummaries(bookingID uuid.UUID) ([]map[string]interface{}, error) {
	type row struct {
		ID             uuid.UUID
		ServiceExtraID uuid.UUID
		Name           string
		DeutschName    *string
		Quantity       int
		PriceAtBooking int64
	}
	var rows []row
	if err := database.DB.Table("booking_extras").Select("booking_extras.id, booking_extras.service_extra_id, service_extras.name, service_extras.deutsch_extra_name as deutsch_name, booking_extras.quantity, booking_extras.price_at_booking").
		Joins("JOIN service_extras ON service_extras.id = booking_extras.service_extra_id").
		Where("booking_extras.booking_id = ?", bookingID).
		Scan(&rows).Error; err != nil {
		return nil, err
	}

	extras := make([]map[string]interface{}, 0, len(rows))
	for _, r := range rows {
		extras = append(extras, map[string]interface{}{
			"id":                 r.ID,
			"service_extra_id":   r.ServiceExtraID,
			"name":               r.Name,
			"deutsch_extra_name": r.DeutschName,
			"quantity":           r.Quantity,
			"price_at_booking":   r.PriceAtBooking,
		})
	}
	return extras, nil
}

func getJobPhotos(bookingID uuid.UUID) ([]map[string]interface{}, error) {
	var photos []models.JobPhoto
	if err := database.DB.Where("booking_id = ?", bookingID).Find(&photos).Error; err != nil {
		return nil, err
	}
	out := make([]map[string]interface{}, 0, len(photos))
	for _, p := range photos {
		out = append(out, map[string]interface{}{
			"id":                p.ID,
			"file_url":          p.FileURL,
			"original_filename": p.OriginalFilename,
			"media_type":        p.MediaType,
			"note":              p.Note,
			"public_id":         p.PublicID,
			"storage_provider":  p.StorageProvider,
			"uploaded_at":       p.UploadedAt,
		})
	}
	return out, nil
}

func DeleteJobPhoto(bookingID string, photoID string, cleanerID uuid.UUID) error {
	booking, err := GetCleanerBooking(bookingID, cleanerID, nil)
	if err != nil {
		return err
	}

	pID, err := uuid.Parse(photoID)
	if err != nil {
		return errors.New("invalid photo id")
	}

	var photo models.JobPhoto
	if err := database.DB.Where("id = ? AND booking_id = ? AND cleaner_id = ?", pID, booking.ID, cleanerID).First(&photo).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("photo not found")
		}
		return err
	}

	if photo.StorageProvider == "cloudinary" && photo.PublicID != "" {
		settings, sErr := GetPlatformSettings()
		if sErr != nil {
			settings = nil
		}
		if err := utils.DeleteCloudinaryAsset(photo.PublicID, settings); err != nil {
			log.Printf("[job photo] warning: failed to delete cloudinary asset %s: %v", photo.PublicID, err)
		}
	} else if photo.StorageProvider == "local" {
		_ = utils.DeleteUploadedFile(photo.FileURL)
	}

	if err := database.DB.Delete(&photo).Error; err != nil {
		return err
	}

	return nil
}

func updateCleanerResponseRate(cleanerID uuid.UUID, accepted bool) error {
	return database.DB.Transaction(func(tx *gorm.DB) error {
		return updateCleanerResponseRateTx(tx, cleanerID, accepted)
	})
}

func updateCleanerResponseRateTx(tx *gorm.DB, cleanerID uuid.UUID, accepted bool) error {
	var profile models.CleanerProfile
	if err := tx.Where("user_id = ?", cleanerID).First(&profile).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			profile = models.CleanerProfile{UserID: cleanerID}
			if err := tx.Create(&profile).Error; err != nil {
				return err
			}
		} else {
			return err
		}
	}

	// Recompute from all notifications instead of incrementally using the
	// previous aggregate. This includes expired unanswered invitations and is
	// safe when accept/decline requests arrive concurrently.
	return syncCleanerMetricsTx(tx, cleanerID)
}
