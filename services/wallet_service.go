package services

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// WalletTransactionDTO is a view model for cleaner wallet history events.
// This is not a persisted DB model; it is built from booking and payout records.
type WalletTransactionDTO struct {
	ID          string    `json:"id"`
	Type        string    `json:"type"`
	Description string    `json:"description"`
	Amount      int64     `json:"amount"`
	Status      string    `json:"status"`
	ReferenceID string    `json:"reference_id"`
	CreatedAt   time.Time `json:"created_at"`
}

func GetCommissionRate(cleanerID string, db *gorm.DB) float64 {
	if db == nil {
		db = database.DB
	}

	// 1. A per-cleaner override rule takes precedence, if one is active for this cleaner.
	if cleanerID != "" {
		if uid, err := uuid.Parse(cleanerID); err == nil {
			rule, err := GetActiveCommissionRule(&cleanerID, db)
			if err == nil && rule != nil && rule.CleanerID != nil && *rule.CleanerID == uid {
				return rule.Rate
			}
		}
	}

	// 2. Fall back to the platform-wide default commission rule (cleaner_id IS NULL).
	// This is the rule created/updated by PUT /api/v1/admin/commission when no specific
	// cleaner is targeted. Previously this lookup was missing entirely, so admin updates
	// to the platform-wide rate never actually took effect anywhere.
	if rule, err := GetActiveCommissionRule(nil, db); err == nil && rule != nil && rule.CleanerID == nil {
		return rule.Rate
	}

	// 3. Use platform settings tier rates as the final fallback (e.g. standard_commission_rate).
	tier, err := GetCleanerTier(cleanerID, db)
	if err != nil {
		return 0.20
	}

	return GetCommissionRateByTier(tier, db)
}

func GetCleanerEarnings(bookingID string, db *gorm.DB) (grossAmount int64, commission int64, netAmount int64, err error) {
	if db == nil {
		db = database.DB
	}

	bID, err := uuid.Parse(bookingID)
	if err != nil {
		return 0, 0, 0, err
	}

	var booking models.Booking
	if err := db.Select("id, cleaner_id, total_price").First(&booking, "id = ?", bID).Error; err != nil {
		return 0, 0, 0, err
	}
	if booking.CleanerID == nil {
		return 0, 0, 0, fmt.Errorf("booking has no cleaner assigned")
	}

	grossAmount = booking.TotalPrice
	rate := GetCommissionRate(booking.CleanerID.String(), db)
	// Float math is only used here to calculate commission on the minor-unit total.
	// We keep storage and comparisons in integer minor units to avoid drift or rounding bugs.
	commission = int64(float64(grossAmount) * rate)
	netAmount = grossAmount - commission
	return grossAmount, commission, netAmount, nil
}

func GetCleanerWalletSummary(cleanerID uuid.UUID) (map[string]interface{}, error) {
	// Same ledger calculation as GetCleanerAvailableForWithdrawal
	// (cleaner_payout_request_service.go) — total net earnings minus every
	// non-failed payout, so a "paid" payout stays subtracted permanently
	// instead of the balance bouncing back up once it's no longer
	// "pending". See that function's comment for the full explanation of
	// why calculateCleanNetBalance's booking_ids-based exclusion can't be
	// used here.
	available, err := GetCleanerAvailableForWithdrawal(cleanerID)
	if err != nil {
		return nil, err
	}

	pendingPayouts, err := calculatePendingPayoutBalance(cleanerID)
	if err != nil {
		return nil, err
	}

	pending, err := calculateCleanNetBalance(cleanerID, []string{"COMPLETED", "REVIEWED"}, "held", false)
	if err != nil {
		return nil, err
	}

	pending += pendingPayouts

	inProgress, err := calculateCleanNetBalance(cleanerID, []string{"IN_PROGRESS"}, "", false)
	if err != nil {
		return nil, err
	}

	totalGross, err := calculateTotalGrossCompleted(cleanerID)
	if err != nil {
		return nil, err
	}
	totalEarnedAllTime := int64(float64(totalGross) * GetCommissionRate(cleanerID.String(), nil))
	if totalEarnedAllTime > totalGross {
		totalEarnedAllTime = totalGross
	}
	totalNet := totalGross - totalEarnedAllTime

	var profile models.CleanerProfile
	if err := database.DB.Select("total_jobs_completed").Where("user_id = ?", cleanerID).First(&profile).Error; err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}

	transactions, err := BuildTransactionHistory(cleanerID.String(), nil)
	if err != nil {
		return nil, err
	}
	if len(transactions) > 5 {
		transactions = transactions[:5]
	}

	settings, err := GetPlatformSettings()
	currency := "NGN"
	if err == nil && settings.Currency != "" {
		currency = settings.Currency
	}

	return map[string]interface{}{
		"available_balance":     available,
		"pending_balance":       pending,
		"in_progress_balance":   inProgress,
		"total_earned_all_time": totalNet,
		"total_jobs_completed":  profile.TotalJobsCompleted,
		"currency":              currency,
		"recent_transactions":   transactions,
	}, nil
}

func BuildTransactionHistory(cleanerID string, db *gorm.DB) ([]WalletTransactionDTO, error) {
	if db == nil {
		db = database.DB
	}

	bookingTxs, err := buildEarningTransactions(cleanerID, db)
	if err != nil {
		return nil, err
	}
	payoutTxs, err := buildPayoutTransactions(cleanerID, db)
	if err != nil {
		return nil, err
	}

	transactions := append(bookingTxs, payoutTxs...)
	sort.Slice(transactions, func(i, j int) bool {
		return transactions[i].CreatedAt.After(transactions[j].CreatedAt)
	})
	return transactions, nil
}

func GetCleanerWalletTransactions(cleanerID uuid.UUID, page, limit int, txType string) ([]WalletTransactionDTO, map[string]interface{}, error) {
	all, err := BuildTransactionHistory(cleanerID.String(), nil)
	if err != nil {
		return nil, nil, err
	}

	filtered := make([]WalletTransactionDTO, 0, len(all))
	for _, tx := range all {
		if txType == "" || tx.Type == txType {
			filtered = append(filtered, tx)
		}
	}

	total := len(filtered)
	start := (page - 1) * limit
	if start > total {
		start = total
	}
	end := start + limit
	if end > total {
		end = total
	}

	meta := map[string]interface{}{
		"total":       total,
		"page":        page,
		"limit":       limit,
		"total_pages": (total + limit - 1) / limit,
	}
	return filtered[start:end], meta, nil
}

func GetCleanerWalletTransactionDetail(cleanerID uuid.UUID, transactionID string) (map[string]interface{}, error) {
	if _, err := uuid.Parse(transactionID); err != nil {
		return nil, err
	}

	// Try booking earning first.
	var booking models.Booking
	err := database.DB.Table("bookings").Where("bookings.id = ? AND bookings.cleaner_id = ? AND bookings.status IN ?", transactionID, cleanerID, []string{"COMPLETED", "REVIEWED"}).
		Joins("JOIN payments ON payments.booking_id = bookings.id AND payments.status = ?", "captured").
		First(&booking).Error
	if err == nil {
		return buildEarningDetail(&booking)
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	var payout models.Payout
	if err := database.DB.Where("id = ? AND cleaner_id = ?", transactionID, cleanerID).First(&payout).Error; err != nil {
		return nil, err
	}
	return buildPayoutDetail(&payout)
}

func GetCleanerPayouts(cleanerID uuid.UUID, page, limit int, status string) ([]map[string]interface{}, map[string]interface{}, error) {
	query := database.DB.Model(&models.Payout{}).Where("cleaner_id = ?", cleanerID)
	if status != "" {
		query = query.Where("status = ?", status)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, nil, err
	}

	var payouts []models.Payout
	if err := query.Order("created_at desc").Offset((page - 1) * limit).Limit(limit).Find(&payouts).Error; err != nil {
		return nil, nil, err
	}

	result := make([]map[string]interface{}, 0, len(payouts))
	for _, p := range payouts {
		result = append(result, map[string]interface{}{
			"id":           p.ID,
			"amount":       p.Amount,
			"net_amount":   p.NetAmount,
			"status":       p.Status,
			"source":       p.Source,
			"period_start": p.PeriodStart,
			"period_end":   p.PeriodEnd,
			"paid_at":      p.PaidAt,
			"provider":     p.Provider,
		})
	}

	meta := map[string]interface{}{
		"total":       total,
		"page":        page,
		"limit":       limit,
		"total_pages": (total + int64(limit) - 1) / int64(limit),
	}
	return result, meta, nil
}

func GetCleanerPayoutDetail(cleanerID uuid.UUID, payoutID string) (map[string]interface{}, error) {
	var payout models.Payout
	if err := database.DB.Where("id = ? AND cleaner_id = ?", payoutID, cleanerID).First(&payout).Error; err != nil {
		return nil, err
	}
	return buildPayoutDetail(&payout)
}

// calculateCleanNetBalance sums a cleaner's NET (post-commission) earnings
// across bookings matching the given status/payment filters.
//
// Uses each booking's snapshotted cleaner_net_amount (locked in at
// ApproveBookingCompletion — see models.Booking's field comments) rather
// than recomputing commission from the cleaner's CURRENT rate applied to
// the gross total. That used to be the actual behavior here, and it was
// wrong: if a cleaner's commission rate changes later (tier upgrade, admin
// adjustment), it must never retroactively change what they're owed for
// jobs already completed and paid for — this is real money, not a
// display estimate.
//
// Bookings from before this snapshotting existed (cleaner_net_amount == 0)
// fall back to today's rate applied to just that booking, so old data
// doesn't silently show as €0 — new data is never subject to this
// fallback since it's always snapshotted going forward.
func calculateCleanNetBalance(cleanerID uuid.UUID, statuses []string, paymentStatus string, excludePaidPayouts bool) (int64, error) {
	type bookingAmount struct {
		TotalPrice       int64
		CleanerNetAmount int64
	}

	query := database.DB.Table("bookings").
		Select("bookings.total_price, bookings.cleaner_net_amount").
		Joins("JOIN payments ON payments.booking_id = bookings.id")
	query = query.Where("bookings.cleaner_id = ? AND bookings.status IN ?", cleanerID, statuses)
	if paymentStatus != "" {
		query = query.Where("payments.status = ?", paymentStatus)
	}
	if excludePaidPayouts {
		query = query.Where("NOT EXISTS (SELECT 1 FROM payouts pay WHERE pay.cleaner_id = bookings.cleaner_id AND pay.status != ? AND JSON_CONTAINS(pay.booking_ids, JSON_QUOTE(bookings.id)))", "failed")
	}

	var rows []bookingAmount
	if err := query.Scan(&rows).Error; err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, nil
	}

	var fallbackRate float64
	fallbackRateLoaded := false

	var total int64
	for _, row := range rows {
		if row.CleanerNetAmount > 0 {
			total += row.CleanerNetAmount
			continue
		}
		if !fallbackRateLoaded {
			fallbackRate = GetCommissionRate(cleanerID.String(), nil)
			fallbackRateLoaded = true
		}
		commission := int64(float64(row.TotalPrice) * fallbackRate)
		total += row.TotalPrice - commission
	}

	return total, nil
}

func calculateTotalGrossCompleted(cleanerID uuid.UUID) (int64, error) {
	var gross sql.NullInt64
	if err := database.DB.Table("bookings").Select("SUM(total_price) as total").Where("cleaner_id = ? AND status IN ?", cleanerID, []string{"COMPLETED", "REVIEWED"}).Scan(&gross).Error; err != nil {
		return 0, err
	}
	if !gross.Valid {
		return 0, nil
	}
	return gross.Int64, nil
}

func calculatePendingPayoutBalance(cleanerID uuid.UUID) (int64, error) {
	var pending sql.NullInt64
	if err := database.DB.Model(&models.Payout{}).
		Select("SUM(net_amount) as total").
		Where("cleaner_id = ? AND source = ? AND status IN ? AND deleted_at IS NULL", cleanerID, "cleaner_request", []string{"pending", "processing"}).
		Scan(&pending).Error; err != nil {
		return 0, err
	}
	if pending.Valid {
		return pending.Int64, nil
	}
	return 0, nil
}

func buildEarningTransactions(cleanerID string, db *gorm.DB) ([]WalletTransactionDTO, error) {
	type row struct {
		BookingID     uuid.UUID
		ServiceName   string
		ScheduledDate time.Time
		City          string
		TotalPrice    int64
		CreatedAt     time.Time
		PaymentStatus string
	}

	var rows []row
	if err := db.Table("bookings").Select("bookings.id as booking_id, services.name as service_name, bookings.scheduled_date, addresses.city, bookings.total_price, bookings.updated_at as created_at, payments.status as payment_status").
		Joins("JOIN payments ON payments.booking_id = bookings.id AND payments.status = ?", "captured").
		Joins("JOIN services ON services.id = bookings.service_id").
		Joins("JOIN addresses ON addresses.id = bookings.address_id").
		Where("bookings.cleaner_id = ? AND bookings.status IN ?", cleanerID, []string{"COMPLETED", "REVIEWED"}).
		Order("bookings.updated_at desc").
		Scan(&rows).Error; err != nil {
		return nil, err
	}

	transactions := make([]WalletTransactionDTO, 0, len(rows))
	for _, row := range rows {
		commission := int64(float64(row.TotalPrice) * GetCommissionRate(cleanerID, db))
		net := row.TotalPrice - commission
		description := fmt.Sprintf("%s — %s", row.ServiceName, row.ScheduledDate.Format("02 Jan 2006"))
		transactions = append(transactions, WalletTransactionDTO{
			ID:          row.BookingID.String(),
			Type:        "earning",
			Description: description,
			Amount:      net,
			Status:      row.PaymentStatus,
			ReferenceID: row.BookingID.String(),
			CreatedAt:   row.CreatedAt,
		})
	}
	return transactions, nil
}

func buildPayoutTransactions(cleanerID string, db *gorm.DB) ([]WalletTransactionDTO, error) {
	var payouts []models.Payout
	if err := db.Where("cleaner_id = ?", cleanerID).Order("created_at desc").Find(&payouts).Error; err != nil {
		return nil, err
	}

	transactions := make([]WalletTransactionDTO, 0, len(payouts))
	for _, p := range payouts {
		description := fmt.Sprintf("Payout — %s to %s", p.PeriodStart.Format("02 Jan"), p.PeriodEnd.Format("02 Jan 2006"))
		transactions = append(transactions, WalletTransactionDTO{
			ID:          p.ID.String(),
			Type:        "payout",
			Description: description,
			Amount:      -p.NetAmount,
			Status:      p.Status,
			ReferenceID: p.ID.String(),
			CreatedAt:   p.CreatedAt,
		})
	}
	return transactions, nil
}

func buildEarningDetail(booking *models.Booking) (map[string]interface{}, error) {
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
	gross, commission, net, err := GetCleanerEarnings(booking.ID.String(), nil)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"id":                          booking.ID.String(),
		"type":                        "earning",
		"service_name":                service.Name,
		"deutsch_service_name":        service.DeutschServiceName,
		"deutsch_service_description": service.DeutschDescription,
		"scheduled_date":              booking.ScheduledDate,
		"client_area":                 address.City,
		"extras":                      extras,
		"gross_amount":                gross,
		"commission":                  commission,
		"net_amount":                  net,
		"status":                      "captured",
		"created_at":                  booking.UpdatedAt,
	}, nil
}

func buildPayoutDetail(payout *models.Payout) (map[string]interface{}, error) {
	var bankDetail map[string]interface{}
	if err := json.Unmarshal([]byte(payout.BankDetailSnapshot), &bankDetail); err != nil {
		bankDetail = map[string]interface{}{"error": "invalid bank snapshot"}
	}

	bookingIDs := []string{}
	if err := json.Unmarshal([]byte(payout.BookingIDs), &bookingIDs); err != nil {
		return nil, err
	}

	summaries := make([]map[string]interface{}, 0, len(bookingIDs))
	if len(bookingIDs) > 0 {
		var bookings []models.Booking
		if err := database.DB.Where("id IN ?", bookingIDs).Find(&bookings).Error; err != nil {
			return nil, err
		}
		for _, booking := range bookings {
			var service models.Service
			_ = database.DB.First(&service, "id = ?", booking.ServiceID).Error
			_, _, net, _ := GetCleanerEarnings(booking.ID.String(), nil)
			summaries = append(summaries, map[string]interface{}{
				"booking_id":           booking.ID.String(),
				"service_name":         service.Name,
				"deutsch_service_name": service.DeutschServiceName,
				"scheduled_date":       booking.ScheduledDate,
				"net_amount":           net,
			})
		}
	}

	return map[string]interface{}{
		"id":                   payout.ID.String(),
		"type":                 "payout",
		"amount":               payout.Amount,
		"fee_deducted":         payout.FeeDeducted,
		"net_amount":           payout.NetAmount,
		"status":               payout.Status,
		"source":               payout.Source,
		"provider":             payout.Provider,
		"provider_reference":   payout.ProviderReference,
		"bank_detail_snapshot": bankDetail,
		"booking_ids":          bookingIDs,
		"period_start":         payout.PeriodStart,
		"period_end":           payout.PeriodEnd,
		"paid_at":              payout.PaidAt,
		"created_at":           payout.CreatedAt,
	}, nil
}
