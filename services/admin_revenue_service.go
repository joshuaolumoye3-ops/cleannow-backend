package services

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func resolveRevenueAmount(bookingTotal int64, paymentAmount *int64, paymentStatus string) int64 {
	if paymentAmount != nil && paymentStatus != "failed" && paymentStatus != "refunded" {
		return *paymentAmount
	}
	return bookingTotal
}

func calculateCommissionBreakdown(amount int64, cleanerID *uuid.UUID) (commission int64, net int64, rateUsed float64) {
	if amount <= 0 {
		return 0, 0, 0
	}

	if cleanerID == nil || *cleanerID == uuid.Nil {
		// No cleaner assigned — resolve platform default rate from commission service
		rateUsed = GetCommissionRate("", nil)
		if rateUsed <= 0 {
			rateUsed = 0.20
		}
		commission = int64(float64(amount) * rateUsed)
		return commission, amount - commission, rateUsed
	}

	rateUsed = GetCommissionRate(cleanerID.String(), nil)
	if rateUsed <= 0 {
		rateUsed = 0.20
	}
	commission = int64(float64(amount) * rateUsed)
	return commission, amount - commission, rateUsed
}

// pendingRevenueBookingStatuses are bookings that have captured/held client
// money and are still in-flight — not yet completed (settled) and not
// cancelled/expired/failed. Used to project "pending" commission that will
// become real revenue once these bookings complete.
var pendingRevenueBookingStatuses = []string{
	string(dto.BookingStatusPaymentHeld),
	string(dto.BookingStatusMatching),
	string(dto.BookingStatusConfirmed),
	string(dto.BookingStatusOnTheWay),
	string(dto.BookingStatusInProgress),
	string(dto.BookingStatusReviewing),
	string(dto.BookingStatusNotified),
	string(dto.BookingStatusUnassignedAdminEsc),
	string(dto.BookingStatusDisputed),
}

func GetAdminRevenueSummary(dateFrom, dateTo string) (map[string]interface{}, error) {
	statusFilter := []string{string(dto.BookingStatusCompleted), string(dto.BookingStatusReviewed)}

	var fromTime, toTime *time.Time
	if dateFrom != "" {
		from, err := time.Parse("2006-01-02", dateFrom)
		if err != nil {
			return nil, errors.New("invalid date_from format; expected YYYY-MM-DD")
		}
		fromTime = &from
	}
	if dateTo != "" {
		to, err := time.Parse("2006-01-02", dateTo)
		if err != nil {
			return nil, errors.New("invalid date_to format; expected YYYY-MM-DD")
		}
		to = to.Add(23*time.Hour + 59*time.Minute + 59*time.Second)
		toTime = &to
	}

	type revenueRow struct {
		BookingID     uuid.UUID
		CleanerID     uuid.UUID
		BookingTotal  int64
		PaymentAmount *int64
		PaymentStatus string
		ServiceName   string
		CleanerName   string
		RevenueDate   time.Time
	}

	salesQuery := database.DB.Table("bookings").Select(`
		bookings.id as booking_id,
		bookings.cleaner_id,
		bookings.total_price as booking_total,
		payments.amount as payment_amount,
		payments.status as payment_status,
		services.name as service_name,
		users.full_name as cleaner_name,
		COALESCE(payments.created_at, bookings.updated_at, bookings.created_at) as revenue_date
	`).
		Joins("LEFT JOIN payments ON payments.booking_id = bookings.id").
		Joins("LEFT JOIN services ON services.id = bookings.service_id").
		Joins("LEFT JOIN users ON users.id = bookings.cleaner_id").
		Where("bookings.status IN ?", statusFilter)
	if fromTime != nil {
		salesQuery = salesQuery.Where("COALESCE(payments.created_at, bookings.updated_at, bookings.created_at) >= ?", *fromTime)
	}
	if toTime != nil {
		salesQuery = salesQuery.Where("COALESCE(payments.created_at, bookings.updated_at, bookings.created_at) <= ?", *toTime)
	}

	var salesRows []revenueRow
	if err := salesQuery.Scan(&salesRows).Error; err != nil {
		return nil, err
	}

	var totalRevenue int64
	var totalCommission int64
	var totalBookings int64
	topEarners := make([]map[string]interface{}, 0)
	serviceStats := make([]map[string]interface{}, 0)

	cleanerTotals := map[uuid.UUID]int64{}
	serviceTotals := map[string]struct {
		Revenue int64
		Count   int64
	}{}
	cleanerNames := map[uuid.UUID]string{}

	for _, row := range salesRows {
		revenueAmount := resolveRevenueAmount(row.BookingTotal, row.PaymentAmount, row.PaymentStatus)
		if revenueAmount > 0 {
			totalRevenue += revenueAmount
		}

		if row.CleanerID != uuid.Nil {
			rate := GetCommissionRate(row.CleanerID.String(), nil)
			commission := int64(float64(revenueAmount) * rate)
			net := revenueAmount - commission
			totalCommission += commission
			cleanerTotals[row.CleanerID] += net
			if row.CleanerName != "" {
				cleanerNames[row.CleanerID] = row.CleanerName
			}
		}

		serviceName := row.ServiceName
		if serviceName == "" {
			serviceName = "Unassigned"
		}
		serviceTotals[serviceName] = struct {
			Revenue int64
			Count   int64
		}{
			Revenue: serviceTotals[serviceName].Revenue + revenueAmount,
			Count:   serviceTotals[serviceName].Count + 1,
		}
		if revenueAmount > 0 {
			totalBookings++
		}
	}

	for serviceName, values := range serviceTotals {
		serviceStats = append(serviceStats, map[string]interface{}{
			"service_name":   serviceName,
			"revenue":        values.Revenue,
			"bookings_count": values.Count,
		})
	}
	sort.Slice(serviceStats, func(i, j int) bool {
		return serviceStats[i]["revenue"].(int64) > serviceStats[j]["revenue"].(int64)
	})

	for cleanerID, totalEarned := range cleanerTotals {
		topEarners = append(topEarners, map[string]interface{}{
			"cleaner_id":   cleanerID,
			"full_name":    cleanerNames[cleanerID],
			"total_earned": totalEarned,
		})
	}

	sort.Slice(topEarners, func(i, j int) bool {
		return topEarners[i]["total_earned"].(int64) > topEarners[j]["total_earned"].(int64)
	})
	if len(topEarners) > 10 {
		topEarners = topEarners[:10]
	}

	currency := "NGN"
	averageBookingValue := int64(0)
	if totalBookings > 0 {
		averageBookingValue = totalRevenue / totalBookings
	}

	settings, err := GetPlatformSettings()
	if err == nil && settings.Currency != "" {
		currency = settings.Currency
	}

	currentMonthStart := time.Date(time.Now().Year(), time.Now().Month(), 1, 0, 0, 0, 0, time.UTC)
	lastMonth := time.Now().AddDate(0, -1, 0)
	lastMonthStart := time.Date(lastMonth.Year(), lastMonth.Month(), 1, 0, 0, 0, 0, time.UTC)
	lastMonthEnd := currentMonthStart.Add(-time.Nanosecond)

	var currentMonthRevenue int64
	if err := database.DB.Table("bookings").Select(`
		COALESCE(SUM(
			CASE
				WHEN payments.id IS NOT NULL AND payments.status NOT IN ('failed','refunded') AND payments.amount > 0 THEN payments.amount
				ELSE bookings.total_price
			END
		), 0)
	`).
		Joins("LEFT JOIN payments ON payments.booking_id = bookings.id").
		Where("bookings.status IN ?", statusFilter).
		Where("COALESCE(payments.created_at, bookings.updated_at, bookings.created_at) >= ?", currentMonthStart).
		Scan(&currentMonthRevenue).Error; err != nil {
		return nil, err
	}

	var lastMonthRevenue int64
	if err := database.DB.Table("bookings").Select(`
		COALESCE(SUM(
			CASE
				WHEN payments.id IS NOT NULL AND payments.status NOT IN ('failed','refunded') AND payments.amount > 0 THEN payments.amount
				ELSE bookings.total_price
			END
		), 0)
	`).
		Joins("LEFT JOIN payments ON payments.booking_id = bookings.id").
		Where("bookings.status IN ?", statusFilter).
		Where("COALESCE(payments.created_at, bookings.updated_at, bookings.created_at) >= ? AND COALESCE(payments.created_at, bookings.updated_at, bookings.created_at) <= ?", lastMonthStart, lastMonthEnd).
		Scan(&lastMonthRevenue).Error; err != nil {
		return nil, err
	}

	// Pending: bookings that have client money captured/held and are still
	// in-flight (not yet completed/settled, not cancelled/expired/failed).
	// This projects the commission the platform WILL earn once these
	// bookings complete — distinct from total_commission_earned above,
	// which only counts already-settled (COMPLETED/REVIEWED) bookings.
	type pendingRow struct {
		CleanerID     *uuid.UUID
		BookingTotal  int64
		PaymentAmount *int64
		PaymentStatus string
	}

	pendingQuery := database.DB.Table("bookings").Select(`
		bookings.cleaner_id,
		bookings.total_price as booking_total,
		payments.amount as payment_amount,
		payments.status as payment_status
	`).
		Joins("LEFT JOIN payments ON payments.booking_id = bookings.id").
		Where("bookings.status IN ?", pendingRevenueBookingStatuses)
	if fromTime != nil {
		pendingQuery = pendingQuery.Where("COALESCE(payments.created_at, bookings.updated_at, bookings.created_at) >= ?", *fromTime)
	}
	if toTime != nil {
		pendingQuery = pendingQuery.Where("COALESCE(payments.created_at, bookings.updated_at, bookings.created_at) <= ?", *toTime)
	}

	var pendingRows []pendingRow
	if err := pendingQuery.Scan(&pendingRows).Error; err != nil {
		return nil, err
	}

	var totalPendingBookings int64
	var totalPendingCommission int64
	for _, row := range pendingRows {
		amount := resolveRevenueAmount(row.BookingTotal, row.PaymentAmount, row.PaymentStatus)
		if amount <= 0 {
			continue
		}
		totalPendingBookings++
		var rate float64
		if row.CleanerID != nil {
			rate = GetCommissionRate(row.CleanerID.String(), nil)
		} else {
			rate = GetCommissionRate("", nil)
		}
		totalPendingCommission += int64(float64(amount) * rate)
	}

	return map[string]interface{}{
		"total_revenue_all_time":        totalRevenue,
		"total_revenue_current_month":   currentMonthRevenue,
		"total_revenue_last_month":      lastMonthRevenue,
		"total_commission_earned":       totalCommission,
		"total_paid_to_cleaners":        totalRevenue - totalCommission,
		"total_pending_bookings":        totalPendingBookings,
		"total_pending_commission":      totalPendingCommission,
		"average_booking_value":         averageBookingValue,
		"revenue_by_service":            serviceStats,
		"top_earning_cleaners":          topEarners,
		"currency":                      currency,
		"date_from":                     dateFrom,
		"date_to":                       dateTo,
	}, nil
}

func ListAdminTransactions(status, dateFrom, dateTo, search string, page, limit int) ([]map[string]interface{}, map[string]interface{}, error) {
	if page < 1 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	query := database.DB.Table("payments").Select(
		"payments.id, users.full_name as client_name, payments.booking_id, payments.amount, payments.status, payments.provider, payments.provider_reference, payments.held_for_payout, payments.created_at",
	).
		Joins("JOIN users ON users.id = payments.client_id")

	if status != "" {
		query = query.Where("payments.status = ?", status)
	}
	if dateFrom != "" {
		query = query.Where("payments.created_at >= ?", dateFrom)
	}
	if dateTo != "" {
		query = query.Where("payments.created_at <= ?", dateTo)
	}
	if search != "" {
		pattern := "%" + strings.ToLower(search) + "%"
		query = query.Where("LOWER(users.full_name) LIKE ? OR LOWER(users.email) LIKE ? OR LOWER(payments.provider_reference) LIKE ?", pattern, pattern, pattern)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, nil, err
	}

	var rows []struct {
		ID                uuid.UUID
		ClientName        string
		BookingID         uuid.UUID
		Amount            int64
		Status            string
		Provider          string
		ProviderReference *string
		HeldForPayout     bool
		CreatedAt         time.Time
	}
	if err := query.Order("payments.created_at desc").Offset((page - 1) * limit).Limit(limit).Scan(&rows).Error; err != nil {
		return nil, nil, err
	}

	items := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		items = append(items, map[string]interface{}{
			"id":                 row.ID,
			"client_name":        row.ClientName,
			"booking_id":         row.BookingID,
			"amount":             row.Amount,
			"status":             row.Status,
			"provider":           row.Provider,
			"provider_reference": row.ProviderReference,
			"held_for_payout":    row.HeldForPayout,
			"created_at":         row.CreatedAt,
		})
	}

	meta := map[string]interface{}{
		"total":       total,
		"page":        page,
		"limit":       limit,
		"total_pages": (total + int64(limit) - 1) / int64(limit),
	}

	return items, meta, nil
}

func GetAdminTransactionDetail(paymentID string) (map[string]interface{}, error) {
	id, err := uuid.Parse(paymentID)
	if err != nil {
		return nil, err
	}

	var payment models.Payment
	if err := database.DB.First(&payment, "id = ?", id).Error; err != nil {
		return nil, err
	}

	var client models.User
	if err := database.DB.Select("full_name, email").First(&client, "id = ?", payment.ClientID).Error; err != nil {
		return nil, err
	}

	result := map[string]interface{}{
		"payment": map[string]interface{}{
			"id":                 payment.ID,
			"booking_id":         payment.BookingID,
			"client_id":          payment.ClientID,
			"amount":             payment.Amount,
			"status":             payment.Status,
			"provider":           payment.Provider,
			"provider_reference": payment.ProviderReference,
			"held_for_payout":    payment.HeldForPayout,
			"payout_hold_reason": payment.PayoutHoldReason,
			"payout_id":          payment.PayoutID,
			"created_at":         payment.CreatedAt,
		},
		"client": map[string]interface{}{
			"full_name": client.FullName,
			"email":     client.Email,
		},
	}

	var booking models.Booking
	if err := database.DB.First(&booking, "id = ?", payment.BookingID).Error; err == nil {
		bookingSummary := map[string]interface{}{
			"id":             booking.ID,
			"service_id":     booking.ServiceID,
			"scheduled_date": booking.ScheduledDate,
			"status":         booking.Status,
			"total_price":    booking.TotalPrice,
		}
		if booking.CleanerID != nil {
			var cleaner models.User
			if err := database.DB.Select("full_name").First(&cleaner, "id = ?", booking.CleanerID).Error; err == nil {
				bookingSummary["cleaner_name"] = cleaner.FullName
			}
		}
		result["booking"] = bookingSummary

		baseAmount := payment.Amount
		if baseAmount <= 0 {
			baseAmount = booking.TotalPrice
		}
		paymentCommission, netEarnings, _ := calculateCommissionBreakdown(baseAmount, booking.CleanerID)
		result["earnings"] = map[string]interface{}{
			"gross":      baseAmount,
			"commission": paymentCommission,
			"net":        netEarnings,
		}
	}

	var refunds []models.Refund
	if err := database.DB.Where("payment_id = ?", payment.ID).Order("created_at asc").Find(&refunds).Error; err != nil {
		return nil, err
	}
	result["refunds"] = refunds
	result["refundable_amount"] = payment.Amount
	if len(refunds) > 0 {
		var refundedTotal int64
		for _, refund := range refunds {
			refundedTotal += refund.Amount
		}
		result["refundable_amount"] = payment.Amount - refundedTotal
	}
	if booking.Status != "" && !isCancelledBookingStatus(booking.Status) {
		result["refundable_amount"] = int64(0)
	}

	result["payment"] = map[string]interface{}{
		"id":                 payment.ID,
		"booking_id":         payment.BookingID,
		"client_id":          payment.ClientID,
		"amount":             payment.Amount,
		"status":             payment.Status,
		"provider":           payment.Provider,
		"provider_reference": payment.ProviderReference,
		"held_for_payout":    payment.HeldForPayout,
		"payout_hold_reason": payment.PayoutHoldReason,
		"payout_id":          payment.PayoutID,
		"created_at":         payment.CreatedAt,
		"refundable_amount":  result["refundable_amount"],
	}

	if payment.PayoutID != nil {
		var payout models.Payout
		if err := database.DB.First(&payout, "id = ?", payment.PayoutID).Error; err == nil {
			result["payout"] = payout
		}
	}

	return result, nil
}

func IssuePaymentRefund(paymentID string, amount int64, reason, actor string, db *gorm.DB) (*models.Refund, error) {
	if db == nil {
		db = database.DB
	}

	if strings.TrimSpace(reason) == "" {
		return nil, errors.New("refund reason is required")
	}
	if amount <= 0 {
		return nil, errors.New("refund amount must be greater than zero")
	}

	pid, err := uuid.Parse(paymentID)
	if err != nil {
		return nil, errors.New("invalid payment id")
	}

	var payment models.Payment
	if err := db.First(&payment, "id = ?", pid).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("payment not found")
		}
		return nil, err
	}

	var booking models.Booking
	if err := db.First(&booking, "id = ?", payment.BookingID).Error; err != nil {
		return nil, errors.New("associated booking not found")
	}
	if !isCancelledBookingStatus(booking.Status) {
		return nil, fmt.Errorf("refunds are only allowed for cancelled bookings; current booking status is %q", booking.Status)
	}
	if payment.Status == "refunded" {
		return nil, errors.New("this payment has already been fully refunded")
	}

	var alreadyRefunded int64
	if err := db.Model(&models.Refund{}).
		Where("payment_id = ?", payment.ID).
		Select("COALESCE(SUM(amount),0)").
		Scan(&alreadyRefunded).Error; err != nil {
		return nil, err
	}

	remainingRefundable := payment.Amount - alreadyRefunded
	if remainingRefundable <= 0 {
		return nil, errors.New("no refundable amount remains for this payment")
	}
	if amount > remainingRefundable {
		return nil, fmt.Errorf("refund amount exceeds remaining refundable balance: requested %d, remaining %d", amount, remainingRefundable)
	}

	refund := &models.Refund{
		BookingID:   booking.ID,
		PaymentID:   payment.ID,
		Amount:      amount,
		FeeDeducted: 0,
		Reason:      reason,
		Status:      "pending",
	}

	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(refund).Error; err != nil {
			return err
		}
		if payment.Status == "captured" || payment.Status == "held" {
			payment.Status = "refunded"
			if err := tx.Save(&payment).Error; err != nil {
				return err
			}
		}
		return createAdminBookingStatusLog(tx, &booking, booking.Status, reason)
	}); err != nil {
		return nil, err
	}

	return refund, nil
}
