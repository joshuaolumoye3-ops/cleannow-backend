package services

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var adminBookingStatuses = map[string]bool{
	string(dto.BookingStatusDraft):               true,
	string(dto.BookingStatusPendingPayment):      true,
	string(dto.BookingStatusPaymentHeld):         true,
	string(dto.BookingStatusMatching):            true,
	string(dto.BookingStatusConfirmed):           true,
	string(dto.BookingStatusOnTheWay):            true,
	string(dto.BookingStatusInProgress):          true,
	string(dto.BookingStatusCompleted):           true,
	string(dto.BookingStatusReviewed):            true,
	string(dto.BookingStatusPaymentFailed):       true,
	string(dto.BookingStatusBookingExpired):      true,
	string(dto.BookingStatusCancelledFullRefund): true,
	string(dto.BookingStatusCancelledWithFee):    true,
	string(dto.BookingStatusUnassignedAdminEsc):  true,
	string(dto.BookingStatusNotified):            true,
	string(dto.BookingStatusDisputed):            true,
}

func isValidBookingStatus(status string) bool {
	return adminBookingStatuses[status]
}

type adminBookingListItem struct {
	ID            string    `json:"id"`
	ClientName    string    `json:"client_name"`
	CleanerName   *string   `json:"cleaner_name,omitempty"`
	ServiceName   string    `json:"service_name"`
	ScheduledDate string    `json:"scheduled_date"`
	ScheduledTime string    `json:"scheduled_time"`
	Status        string    `json:"status"`
	TotalPrice    int64     `json:"total_price"`
	CreatedAt     time.Time `json:"created_at"`
}

func parseCommaSeparatedValues(value string) []string {
	if value == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	results := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			results = append(results, trimmed)
		}
	}
	return results
}

func ListAdminBookings(status string, serviceID, cleanerID, clientID *string, dateFrom, dateTo, search string, page, limit int, sort, order string) ([]adminBookingListItem, map[string]interface{}, error) {
	if page < 1 {
		page = 1
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	if sort != "scheduled_date" {
		sort = "created_at"
	}
	order = strings.ToLower(order)
	if order != "asc" {
		order = "desc"
	}

	query := database.DB.Table("bookings b").
		Select("b.id, client.full_name AS client_name, cleaner.full_name AS cleaner_name, s.name AS service_name, DATE_FORMAT(b.scheduled_date, '%Y-%m-%d') AS scheduled_date, b.scheduled_time, b.status, b.total_price, b.created_at").
		Joins("JOIN users client ON client.id = b.client_id").
		Joins("LEFT JOIN users cleaner ON cleaner.id = b.cleaner_id").
		Joins("JOIN services s ON s.id = b.service_id")

	statuses := parseCommaSeparatedValues(status)
	if len(statuses) > 0 {
		query = query.Where("b.status IN ?", statuses)
	}
	if serviceID != nil {
		query = query.Where("b.service_id = ?", *serviceID)
	}
	if cleanerID != nil {
		query = query.Where("b.cleaner_id = ?", *cleanerID)
	}
	if clientID != nil {
		query = query.Where("b.client_id = ?", *clientID)
	}
	if dateFrom != "" {
		from, err := time.Parse("2006-01-02", dateFrom)
		if err != nil {
			return nil, nil, errors.New("invalid date_from")
		}
		query = query.Where("b.scheduled_date >= ?", from)
	}
	if dateTo != "" {
		to, err := time.Parse("2006-01-02", dateTo)
		if err != nil {
			return nil, nil, errors.New("invalid date_to")
		}
		query = query.Where("b.scheduled_date <= ?", to)
	}
	if strings.TrimSpace(search) != "" {
		like := "%" + strings.TrimSpace(search) + "%"
		query = query.Where("(client.full_name LIKE ? OR client.email LIKE ? OR cleaner.full_name LIKE ? OR cleaner.email LIKE ?)", like, like, like, like)
	}

	var total int64
	countQuery := query.Session(&gorm.Session{})
	if err := countQuery.Count(&total).Error; err != nil {
		return nil, nil, err
	}

	orderBy := "b.created_at"
	if sort == "scheduled_date" {
		orderBy = "b.scheduled_date"
	}

	items := make([]adminBookingListItem, 0)
	if err := query.Order(orderBy + " " + order).
		Offset((page - 1) * limit).
		Limit(limit).
		Scan(&items).Error; err != nil {
		return nil, nil, err
	}

	meta := map[string]interface{}{
		"total":       total,
		"page":        page,
		"limit":       limit,
		"total_pages": (total + int64(limit) - 1) / int64(limit),
	}

	return items, meta, nil
}

func GetAdminBookingDetail(bookingID string) (map[string]interface{}, error) {
	bookingUUID, err := uuid.Parse(bookingID)
	if err != nil {
		return nil, errors.New("invalid booking id")
	}

	var booking models.Booking
	if err := database.DB.
		Preload("BookingExtras").
		Preload("StatusLogs", func(db *gorm.DB) *gorm.DB {
			return db.Order("created_at asc")
		}).
		First(&booking, "id = ?", bookingUUID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("booking not found")
		}
		return nil, err
	}

	var client models.User
	if err := database.DB.Select("id, email, full_name, phone, role").First(&client, "id = ?", booking.ClientID).Error; err != nil {
		return nil, err
	}

	var cleaner *models.User
	if booking.CleanerID != nil {
		var cleanerUser models.User
		if err := database.DB.Select("id, email, full_name, phone, role").First(&cleanerUser, "id = ?", *booking.CleanerID).Error; err == nil {
			cleaner = &cleanerUser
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

	var payment *models.Payment
	if booking.PaymentID != nil {
		var p models.Payment
		if err := database.DB.First(&p, "id = ?", *booking.PaymentID).Error; err == nil {
			payment = &p
		}
	}

	refunds := make([]models.Refund, 0)
	if err := database.DB.Where("booking_id = ?", booking.ID).Order("created_at asc").Find(&refunds).Error; err != nil {
		return nil, err
	}

	var review *models.Review
	var reviewRecord models.Review
	if err := database.DB.Where("booking_id = ?", booking.ID).First(&reviewRecord).Error; err == nil {
		review = &reviewRecord
	}

	// Determine commission rate dynamically using cleaner commission rules / platform settings.
	// Nil-guard booking.CleanerID since it's not assigned until a cleaner accepts the job.
	var rate float64
	appliedTier := TierStandard
	if booking.CleanerID != nil {
		rate = GetCommissionRate(booking.CleanerID.String(), nil)
		if t, err := GetCleanerTier(booking.CleanerID.String(), nil); err == nil {
			appliedTier = t
		}
	} else {
		rate = GetCommissionRate("", nil)
	}
	platformAmount := int64(float64(booking.TotalPrice) * rate)
	cleanerNetAmount := booking.TotalPrice - platformAmount

	// Full tier-rate schedule (standard / loyal provider / top provider), each as both
	// a percentage and the amount it translates to for this booking's total_price.
	// Shown regardless of whether a cleaner is assigned yet, so admins can see the
	// whole commission structure and how it applies to this specific booking.
	standardRate := GetCommissionRateByTier(TierStandard, nil)
	loyalRate := GetCommissionRateByTier(TierLoyalProvider, nil)
	topRate := GetCommissionRateByTier(TierTopProvider, nil)

	commissionBreakdown := map[string]interface{}{
		"standard": map[string]interface{}{
			"percentage": int(math.Round(standardRate * 100)),
			"amount":     int64(float64(booking.TotalPrice) * standardRate),
		},
		"loyal_provider": map[string]interface{}{
			"percentage": int(math.Round(loyalRate * 100)),
			"amount":     int64(float64(booking.TotalPrice) * loyalRate),
		},
		"top_provider": map[string]interface{}{
			"percentage": int(math.Round(topRate * 100)),
			"amount":     int64(float64(booking.TotalPrice) * topRate),
		},
	}

	return map[string]interface{}{
		"booking":              booking,
		"service":              service,
		"address":              address,
		"client":               client,
		"cleaner":              cleaner,
		"payment":              payment,
		"refunds":              refunds,
		"review":               review,
		"status_logs":          booking.StatusLogs,
		"applied_tier":         appliedTier,
		"platform_percentage":  int(math.Round(rate * 100)),
		"platform_amount":      platformAmount,
		"cleaner_net_amount":   cleanerNetAmount,
		"commission_breakdown": commissionBreakdown,
	}, nil
}

func OverrideBookingStatus(bookingID, newStatus, reason, adminID string) error {
	normalizedStatus := normalizeAdminBookingStatus(newStatus)
	if !isValidBookingStatus(normalizedStatus) {
		return fmt.Errorf("invalid booking status: %s", newStatus)
	}

	bookingUUID, err := uuid.Parse(bookingID)
	if err != nil {
		return errors.New("invalid booking id")
	}

	adminUUID, err := uuid.Parse(adminID)
	if err != nil {
		return errors.New("invalid admin id")
	}

	var booking models.Booking
	if err := database.DB.First(&booking, "id = ?", bookingUUID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("booking not found")
		}
		return err
	}

	return database.DB.Transaction(func(tx *gorm.DB) error {
		if booking.Status == normalizedStatus {
			if isCancelledBookingStatus(normalizedStatus) {
				if _, err := ensureCancelledBookingRefundAndPayout(tx, &booking, reason); err != nil {
					return err
				}
				message := &models.ChatMessage{
					BookingID:   booking.ID,
					SenderID:    adminUUID,
					SenderRole:  "cleaner",
					MessageType: "text",
					Content:     fmt.Sprintf("Your booking was cancelled by an admin. %s", reason),
				}
				if err := tx.Create(message).Error; err != nil {
					return err
				}
			}
			return createAdminBookingStatusLog(tx, &booking, normalizedStatus, reason)
		}
		if err := TransitionBookingStatus(tx, &booking, normalizedStatus, reason, "admin"); err != nil {
			return err
		}

		if isCancelledBookingStatus(normalizedStatus) {
			if _, err := ensureCancelledBookingRefundAndPayout(tx, &booking, reason); err != nil {
				return err
			}
			message := &models.ChatMessage{
				BookingID:   booking.ID,
				SenderID:    adminUUID,
				SenderRole:  "cleaner",
				MessageType: "text",
				Content:     fmt.Sprintf("Your booking was cancelled by an admin. %s", reason),
			}
			if err := tx.Create(message).Error; err != nil {
				return err
			}
		}

		statusBody := fmt.Sprintf("The booking status was updated to %s by an admin.", normalizedStatus)
		data := map[string]interface{}{"booking_id": booking.ID.String(), "status": normalizedStatus}
		if err := DispatchNotification(DispatchParams{UserID: booking.ClientID.String(), EventType: models.EventAdminMessage, Title: "Booking status updated", Body: statusBody, Data: data}, tx); err != nil {
			return err
		}
		if booking.CleanerID != nil {
			if err := DispatchNotification(DispatchParams{UserID: booking.CleanerID.String(), EventType: models.EventAdminMessage, Title: "Booking status updated", Body: statusBody, Data: data}, tx); err != nil {
				return err
			}
		}
		return nil
	})
}

func DeleteBooking(bookingID, reason string) error {
	bookingUUID, err := uuid.Parse(bookingID)
	if err != nil {
		return errors.New("invalid booking id")
	}

	trimmedReason := strings.TrimSpace(reason)
	if trimmedReason == "" {
		return errors.New("reason is required")
	}

	var booking models.Booking
	if err := database.DB.First(&booking, "id = ?", bookingUUID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("booking not found")
		}
		return err
	}

	return database.DB.Transaction(func(tx *gorm.DB) error {
		if booking.DeletedAt.Valid {
			return errors.New("booking already deleted")
		}

		targetStatus := string(dto.BookingStatusCancelledFullRefund)
		if booking.Status == string(dto.BookingStatusCancelledWithFee) || booking.Status == string(dto.BookingStatusCancelledFullRefund) || booking.Status == string(dto.BookingStatusBookingExpired) {
			targetStatus = booking.Status
		}

		if err := TransitionBookingStatus(tx, &booking, targetStatus, trimmedReason, "admin"); err != nil {
			return err
		}

		var payment models.Payment
		if booking.PaymentID != nil {
			if err := tx.First(&payment, "id = ?", *booking.PaymentID).Error; err == nil {
				var existingRefunded int64
				if err := tx.Model(&models.Refund{}).
					Where("booking_id = ?", booking.ID).
					Select("COALESCE(SUM(amount), 0)").
					Scan(&existingRefunded).Error; err != nil {
					return err
				}
				if existingRefunded <= 0 && payment.Amount > 0 {
					refundAmount := booking.TotalPrice
					if payment.Amount > 0 && payment.Amount < refundAmount {
						refundAmount = payment.Amount
					}
					refund := &models.Refund{
						BookingID:   booking.ID,
						PaymentID:   *booking.PaymentID,
						Amount:      refundAmount,
						FeeDeducted: 0,
						Reason:      trimmedReason,
						Status:      "pending",
					}
					if err := tx.Create(refund).Error; err != nil {
						return err
					}
				}
			}
		}

		if err := tx.Delete(&booking).Error; err != nil {
			return err
		}

		return DispatchNotification(DispatchParams{
			UserID:    booking.ClientID.String(),
			EventType: models.EventRefundDetailsRequested,
			Title:     "Booking removed by admin",
			Body:      fmt.Sprintf("Your booking was removed by admin and a refund request is being prepared. %s", trimmedReason),
			Data: map[string]interface{}{
				"booking_id": booking.ID.String(),
				"category":   "refund",
			},
		}, tx)
	})
}

func RequestBookingRefundDetails(bookingID, reason string) error {
	bookingUUID, err := uuid.Parse(bookingID)
	if err != nil {
		return errors.New("invalid booking id")
	}

	trimmedReason := strings.TrimSpace(reason)
	if trimmedReason == "" {
		return errors.New("reason is required")
	}

	var booking models.Booking
	if err := database.DB.First(&booking, "id = ?", bookingUUID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("booking not found")
		}
		return err
	}

	return database.DB.Transaction(func(tx *gorm.DB) error {
		message := &models.ChatMessage{
			BookingID:   booking.ID,
			SenderID:    booking.ClientID,
			SenderRole:  "client",
			MessageType: "text",
			Content:     fmt.Sprintf("Admin requested your bank account details to process the refund for this booking. %s", trimmedReason),
		}
		if err := tx.Create(message).Error; err != nil {
			return err
		}

		return DispatchNotification(DispatchParams{
			UserID:    booking.ClientID.String(),
			EventType: models.EventRefundDetailsRequested,
			Title:     "Refund details requested",
			Body:      "Please share your bank account details so the refund can be processed.",
			Data: map[string]interface{}{
				"booking_id": booking.ID.String(),
				"category":   "refund",
			},
		}, tx)
	})
}

func OverrideBookingCleaner(bookingID, cleanerID, reason string) error {
	bookingUUID, err := uuid.Parse(bookingID)
	if err != nil {
		return errors.New("invalid booking id")
	}
	cleanerUUID, err := uuid.Parse(cleanerID)
	if err != nil {
		return errors.New("invalid cleaner id")
	}

	var booking models.Booking
	if err := database.DB.First(&booking, "id = ?", bookingUUID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("booking not found")
		}
		return err
	}

	var profile models.CleanerProfile
	if err := database.DB.Where("user_id = ? AND status = ?", cleanerUUID, "approved").First(&profile).Error; err != nil {
		return errors.New("cleaner not found or not approved")
	}

	return database.DB.Transaction(func(tx *gorm.DB) error {
		previousCleanerID := booking.CleanerID
		currentStatus := booking.Status
		booking.CleanerID = &cleanerUUID
		if err := tx.Save(&booking).Error; err != nil {
			return err
		}

		if err := createAdminBookingStatusLog(tx, &booking, currentStatus, reason); err != nil {
			return err
		}

		if previousCleanerID != nil && *previousCleanerID != cleanerUUID {
			if err := DispatchNotification(DispatchParams{
				UserID:    previousCleanerID.String(),
				EventType: models.EventJobReassignedByAdmin,
				Title:     "Booking reassigned by admin",
				Body:      fmt.Sprintf("Booking %s was reassigned to another cleaner.", booking.ID.String()),
				Data: map[string]interface{}{
					"booking_id": booking.ID.String(),
				},
			}, tx); err != nil {
				return err
			}
		}

		return nil
	})
}

func isCancelledBookingStatus(status string) bool {
	switch status {
	case string(dto.BookingStatusCancelledFullRefund), string(dto.BookingStatusCancelledWithFee), string(dto.BookingStatusBookingExpired):
		return true
	default:
		return false
	}
}

func ForceCancelBooking(bookingID, reason string, refundAmount *int64) (*models.Refund, error) {
	bookingUUID, err := uuid.Parse(bookingID)
	if err != nil {
		return nil, errors.New("invalid booking id")
	}

	var booking models.Booking
	if err := database.DB.First(&booking, "id = ?", bookingUUID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("booking not found")
		}
		return nil, err
	}

	originalAmount := booking.TotalPrice
	var payment models.Payment
	if booking.PaymentID != nil {
		if err := database.DB.First(&payment, "id = ?", *booking.PaymentID).Error; err == nil {
			originalAmount = payment.Amount
		}
	}

	if refundAmount != nil && *refundAmount > originalAmount {
		return nil, errors.New("refund amount cannot exceed original payment amount")
	}

	cancellationStatus := string(dto.BookingStatusCancelledWithFee)
	if refundAmount != nil && *refundAmount == originalAmount {
		cancellationStatus = string(dto.BookingStatusCancelledFullRefund)
	}

	var refund *models.Refund
	if err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := TransitionBookingStatus(tx, &booking, cancellationStatus, reason, "admin"); err != nil {
			return err
		}

		if refundAmount != nil && *refundAmount > 0 {
			if booking.PaymentID == nil {
				return errors.New("payment record required to issue refund")
			}
			refund = &models.Refund{
				BookingID:   booking.ID,
				PaymentID:   *booking.PaymentID,
				Amount:      *refundAmount,
				FeeDeducted: originalAmount - *refundAmount,
				Reason:      reason,
				Status:      "pending",
			}
			if err := tx.Create(refund).Error; err != nil {
				return err
			}
		} else {
			var err error
			refund, err = ensureCancelledBookingRefundAndPayout(tx, &booking, reason)
			if err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return refund, nil
}

func IssueBookingRefund(bookingID string, amount int64, reason string) (*models.Refund, error) {
	bookingUUID, err := uuid.Parse(bookingID)
	if err != nil {
		return nil, errors.New("invalid booking id")
	}

	var booking models.Booking
	if err := database.DB.First(&booking, "id = ?", bookingUUID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("booking not found")
		}
		return nil, err
	}

	if booking.PaymentID == nil {
		return nil, errors.New("payment record required to issue refund")
	}

	var payment models.Payment
	if err := database.DB.First(&payment, "id = ?", *booking.PaymentID).Error; err != nil {
		return nil, errors.New("payment record not found")
	}

	var alreadyRefunded int64
	if err := database.DB.Model(&models.Refund{}).
		Where("booking_id = ?", booking.ID).
		Select("COALESCE(SUM(amount),0)").
		Scan(&alreadyRefunded).Error; err != nil {
		return nil, err
	}

	maxRefundable := payment.Amount - alreadyRefunded
	if amount > maxRefundable {
		return nil, errors.New("refund amount exceeds remaining refundable balance")
	}

	refund := &models.Refund{
		BookingID:   booking.ID,
		PaymentID:   *booking.PaymentID,
		Amount:      amount,
		FeeDeducted: 0,
		Reason:      reason,
		Status:      "pending",
	}

	if err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(refund).Error; err != nil {
			return err
		}
		return createAdminBookingStatusLog(tx, &booking, booking.Status, reason)
	}); err != nil {
		return nil, err
	}

	return refund, nil
}

func createAdminBookingStatusLog(tx *gorm.DB, booking *models.Booking, status, reason string) error {
	fromStatus := booking.Status
	logEntry := &models.BookingStatusLog{
		BookingID:  booking.ID,
		FromStatus: &fromStatus,
		ToStatus:   status,
		Actor:      "admin",
		Reason:     &reason,
	}
	return tx.Create(logEntry).Error
}
