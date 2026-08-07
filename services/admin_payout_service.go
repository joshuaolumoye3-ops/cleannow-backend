package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Admin payout operations act on already-bundled Payout rows.
// This is a separate stage from Module 17's payment-level release/hold logic,
// which decides whether a specific captured payment gets bundled into a Payout.
// Here we finalize or pause the batch itself.

type payoutListRow struct {
	ID          uuid.UUID
	CleanerID   uuid.UUID
	CleanerName string
	Amount      int64
	NetAmount   int64
	Status      string
	Source      string
	BookingIDs  string
	PeriodStart time.Time
	PeriodEnd   time.Time
	PaidAt      *time.Time
	CreatedAt   time.Time
}

type payoutBookingSummary struct {
	BookingID     uuid.UUID `json:"booking_id"`
	ServiceName   string    `json:"service_name"`
	ScheduledDate time.Time `json:"scheduled_date"`
	NetEarnings   int64     `json:"net_earnings"`
}

func parseBookingIDs(jsonPayload string) ([]string, error) {
	var ids []string
	if err := json.Unmarshal([]byte(jsonPayload), &ids); err != nil {
		return nil, err
	}
	return ids, nil
}

func ListAdminPayouts(status, cleanerID, dateFrom, dateTo string, page, limit int) ([]map[string]interface{}, map[string]interface{}, error) {
	if page < 1 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	query := database.DB.Table("payouts").Select(
		"payouts.id, payouts.cleaner_id, users.full_name as cleaner_name, payouts.amount, payouts.net_amount, payouts.status, payouts.source, payouts.booking_ids, payouts.period_start, payouts.period_end, payouts.paid_at, payouts.created_at",
	).Joins("JOIN users ON users.id = payouts.cleaner_id")

	if status != "" {
		query = query.Where("payouts.status = ?", status)
	}
	if cleanerID != "" {
		cid, err := uuid.Parse(cleanerID)
		if err != nil {
			return nil, nil, errors.New("invalid cleaner id")
		}
		query = query.Where("payouts.cleaner_id = ?", cid)
	}
	if dateFrom != "" {
		from, err := time.Parse("2006-01-02", dateFrom)
		if err != nil {
			return nil, nil, errors.New("invalid date_from format; expected YYYY-MM-DD")
		}
		query = query.Where("payouts.created_at >= ?", from)
	}
	if dateTo != "" {
		to, err := time.Parse("2006-01-02", dateTo)
		if err != nil {
			return nil, nil, errors.New("invalid date_to format; expected YYYY-MM-DD")
		}
		query = query.Where("payouts.created_at <= ?", to.Add(23*time.Hour+59*time.Minute+59*time.Second))
	}

	var total int64
	countQuery := query.Session(&gorm.Session{})
	if err := countQuery.Count(&total).Error; err != nil {
		return nil, nil, err
	}

	var rows []payoutListRow
	if err := query.Order("payouts.created_at desc").Offset((page - 1) * limit).Limit(limit).Scan(&rows).Error; err != nil {
		return nil, nil, err
	}

	items := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		bookingIDs, err := parseBookingIDs(row.BookingIDs)
		if err != nil {
			return nil, nil, err
		}
		items = append(items, map[string]interface{}{
			"id":            row.ID,
			"cleaner_name":  row.CleanerName,
			"amount":        row.Amount,
			"net_amount":    row.NetAmount,
			"status":        row.Status,
			"source":        row.Source,
			"booking_count": len(bookingIDs),
			"period_start":  row.PeriodStart,
			"period_end":    row.PeriodEnd,
			"paid_at":       row.PaidAt,
			"created_at":    row.CreatedAt,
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

func GetAdminPayoutDetail(payoutID string) (map[string]interface{}, error) {
	pid, err := uuid.Parse(payoutID)
	if err != nil {
		return nil, errors.New("invalid payout id")
	}

	var payout models.Payout
	if err := database.DB.First(&payout, "id = ?", pid).Error; err != nil {
		return nil, err
	}

	var cleaner models.User
	if err := database.DB.Select("full_name, email").First(&cleaner, "id = ?", payout.CleanerID).Error; err != nil {
		return nil, err
	}

	bankSnapshot, err := ParseBankDetailSnapshot(payout.BankDetailSnapshot)
	if err != nil {
		return nil, err
	}

	bookingIDs, err := parseBookingIDs(payout.BookingIDs)
	if err != nil {
		return nil, err
	}

	var refundRows []models.Refund
	refundTotal := int64(0)
	if len(bookingIDs) > 0 {
		if err := database.DB.Where("booking_id IN ?", bookingIDs).Order("created_at asc").Find(&refundRows).Error; err != nil {
			return nil, err
		}
		for _, refund := range refundRows {
			refundTotal += refund.Amount
		}
	}

	bookings := make([]payoutBookingSummary, 0, len(bookingIDs))
	if len(bookingIDs) > 0 {
		var rows []struct {
			ID            uuid.UUID
			ServiceName   string
			ScheduledDate time.Time
			TotalPrice    int64
			CleanerID     *uuid.UUID
		}
		if err := database.DB.Table("bookings").Select("bookings.id, services.name as service_name, bookings.scheduled_date, bookings.total_price, bookings.cleaner_id").
			Joins("JOIN services ON services.id = bookings.service_id").
			Where("bookings.id IN ?", bookingIDs).
			Order("bookings.scheduled_date desc").
			Scan(&rows).Error; err != nil {
			return nil, err
		}

		for _, row := range rows {
			netEarnings := int64(0)
			if row.CleanerID != nil {
				rate := GetCommissionRate(row.CleanerID.String(), nil)
				commission := int64(float64(row.TotalPrice) * rate)
				netEarnings = row.TotalPrice - commission
			}
			bookings = append(bookings, payoutBookingSummary{
				BookingID:     row.ID,
				ServiceName:   row.ServiceName,
				ScheduledDate: row.ScheduledDate,
				NetEarnings:   netEarnings,
			})
		}
	}

	result := map[string]interface{}{
		"id": payout.ID,
		"cleaner": map[string]interface{}{
			"id":        payout.CleanerID,
			"full_name": cleaner.FullName,
			"email":     cleaner.Email,
		},
		"amount":               payout.Amount,
		"net_amount":           payout.NetAmount,
		"status":               payout.Status,
		"source":               payout.Source,
		"booking_ids":          bookingIDs,
		"booking_count":        len(bookingIDs),
		"bank_detail_snapshot": bankSnapshot,
		"period_start":         payout.PeriodStart,
		"period_end":           payout.PeriodEnd,
		"paid_at":              payout.PaidAt,
		"created_at":           payout.CreatedAt,
		"hold_reason":          payout.HoldReason,
		"refund_total":         refundTotal,
		"refunds":              refundRows,
		"bookings":             bookings,
	}

	return result, nil
}

func processPayoutTransfer(tx *gorm.DB, payout *models.Payout) error {
	if payout.Status != "pending" {
		return errors.New("only pending payouts can be released")
	}

	if payout.BookingIDs == "" {
		return errors.New("payout has no bookings")
	}

	bankSnapshot, err := ParseBankDetailSnapshot(payout.BankDetailSnapshot)
	if err != nil {
		return fmt.Errorf("invalid bank detail snapshot: %w", err)
	}
	if bankSnapshot.AccountNumber == "" || bankSnapshot.BankName == "" {
		return errors.New("bank detail snapshot missing required fields")
	}

	now := time.Now()
	payout.Status = "paid"
	payout.PaidAt = &now
	payout.PeriodEnd = now
	if err := tx.Save(payout).Error; err != nil {
		return err
	}

	return nil
}

func TriggerAllAdminPayouts() (map[string]interface{}, error) {
	var payouts []models.Payout
	if err := database.DB.Where("status = ?", "pending").Find(&payouts).Error; err != nil {
		return nil, err
	}

	summary := map[string]interface{}{
		"total_processed": len(payouts),
		"succeeded":       0,
		"failed":          0,
		"failures":        make([]map[string]interface{}, 0),
	}

	for _, payout := range payouts {
		tx := database.DB.Begin()
		if tx.Error != nil {
			summary["failed"] = summary["failed"].(int) + 1
			summary["failures"] = append(summary["failures"].([]map[string]interface{}), map[string]interface{}{
				"payout_id": payout.ID,
				"reason":    tx.Error.Error(),
			})
			continue
		}

		if err := tx.First(&payout, "id = ?", payout.ID).Error; err != nil {
			tx.Rollback()
			summary["failed"] = summary["failed"].(int) + 1
			summary["failures"] = append(summary["failures"].([]map[string]interface{}), map[string]interface{}{
				"payout_id": payout.ID,
				"reason":    err.Error(),
			})
			continue
		}

		err := processPayoutTransfer(tx, &payout)
		if err != nil {
			payout.Status = "failed"
			if saveErr := tx.Save(&payout).Error; saveErr != nil {
				tx.Rollback()
				summary["failed"] = summary["failed"].(int) + 1
				summary["failures"] = append(summary["failures"].([]map[string]interface{}), map[string]interface{}{
					"payout_id": payout.ID,
					"reason":    fmt.Sprintf("%s; also failed saving failed status: %v", err.Error(), saveErr),
				})
				continue
			}
			tx.Commit()
			summary["failed"] = summary["failed"].(int) + 1
			summary["failures"] = append(summary["failures"].([]map[string]interface{}), map[string]interface{}{
				"payout_id": payout.ID,
				"reason":    err.Error(),
			})
			continue
		}

		if err := tx.Commit().Error; err != nil {
			tx.Rollback()
			summary["failed"] = summary["failed"].(int) + 1
			summary["failures"] = append(summary["failures"].([]map[string]interface{}), map[string]interface{}{
				"payout_id": payout.ID,
				"reason":    err.Error(),
			})
			continue
		}

		_ = DispatchNotification(DispatchParams{
			UserID:    payout.CleanerID.String(),
			EventType: models.EventPayoutProcessed,
			Title:     "Payout completed",
			Body:      "Your payout has been processed and marked as paid.",
			Data: map[string]interface{}{
				"payout_id": payout.ID,
			},
		}, nil)

		summary["succeeded"] = summary["succeeded"].(int) + 1
	}

	return summary, nil
}

func ReleaseAdminPayout(payoutID, notes, adminID string) error {
	pid, err := uuid.Parse(payoutID)
	if err != nil {
		return errors.New("invalid payout id")
	}

	tx := database.DB.Begin()
	if tx.Error != nil {
		return tx.Error
	}

	var payout models.Payout
	if err := tx.First(&payout, "id = ?", pid).Error; err != nil {
		tx.Rollback()
		return err
	}
	if payout.Status != "pending" {
		tx.Rollback()
		return errors.New("only pending payouts can be released")
	}

	if err := processPayoutTransfer(tx, &payout); err != nil {
		tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	_ = DispatchNotification(DispatchParams{
		UserID:    payout.CleanerID.String(),
		EventType: models.EventPayoutProcessed,
		Title:     "Payout completed",
		Body:      "Your payout has been processed and marked as paid.",
		Data: map[string]interface{}{
			"payout_id": payout.ID,
			"notes":     notes,
			"admin_id":  adminID,
		},
	}, nil)

	return nil
}

func HoldAdminPayout(payoutID, reason, adminID string) error {
	pid, err := uuid.Parse(payoutID)
	if err != nil {
		return errors.New("invalid payout id")
	}

	tx := database.DB.Begin()
	if tx.Error != nil {
		return tx.Error
	}

	var payout models.Payout
	if err := tx.First(&payout, "id = ?", pid).Error; err != nil {
		tx.Rollback()
		return err
	}
	if payout.Status != "pending" {
		tx.Rollback()
		return errors.New("only pending payouts can be held")
	}

	payout.Status = "held"
	payout.HoldReason = &reason
	if err := tx.Save(&payout).Error; err != nil {
		tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	return nil
}
