package services

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/cleaners/cleannow-backend/config"
	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
)

type refundListRow struct {
	ID          uuid.UUID
	BookingID   uuid.UUID
	ClientName  string
	Amount      int64
	FeeDeducted int64
	Reason      string
	Status      string
	CreatedAt   time.Time
}

func ListAdminRefunds(status, dateFrom, dateTo string, page, limit int) ([]map[string]interface{}, map[string]interface{}, error) {
	if page < 1 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	query := database.DB.Table("refunds").Select(
		"refunds.id, refunds.booking_id, users.full_name as client_name, refunds.amount, refunds.fee_deducted, refunds.reason, refunds.status, refunds.created_at",
	).Joins("JOIN payments ON payments.id = refunds.payment_id").Joins("JOIN users ON users.id = payments.client_id")

	if status != "" {
		query = query.Where("refunds.status = ?", status)
	}
	if dateFrom != "" {
		from, err := time.Parse("2006-01-02", dateFrom)
		if err != nil {
			return nil, nil, errors.New("invalid date_from format; expected YYYY-MM-DD")
		}
		query = query.Where("refunds.created_at >= ?", from)
	}
	if dateTo != "" {
		to, err := time.Parse("2006-01-02", dateTo)
		if err != nil {
			return nil, nil, errors.New("invalid date_to format; expected YYYY-MM-DD")
		}
		query = query.Where("refunds.created_at <= ?", to.Add(23*time.Hour+59*time.Minute+59*time.Second))
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, nil, err
	}

	var rows []refundListRow
	if err := query.Order("refunds.created_at desc").Offset((page - 1) * limit).Limit(limit).Scan(&rows).Error; err != nil {
		return nil, nil, err
	}

	items := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		truncatedReason := row.Reason
		if len(truncatedReason) > 100 {
			truncatedReason = truncatedReason[:100] + "..."
		}
		items = append(items, map[string]interface{}{
			"id":           row.ID,
			"booking_id":   row.BookingID,
			"client_name":  row.ClientName,
			"amount":       row.Amount,
			"fee_deducted": row.FeeDeducted,
			"reason":       truncatedReason,
			"status":       row.Status,
			"created_at":   row.CreatedAt,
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

func GetAdminRefundDetail(refundID string) (map[string]interface{}, error) {
	rid, err := uuid.Parse(refundID)
	if err != nil {
		return nil, errors.New("invalid refund id")
	}

	var refund models.Refund
	if err := database.DB.First(&refund, "id = ?", rid).Error; err != nil {
		return nil, err
	}

	var payment models.Payment
	if err := database.DB.First(&payment, "id = ?", refund.PaymentID).Error; err != nil {
		return nil, err
	}

	var client models.User
	if err := database.DB.Select("full_name, email").First(&client, "id = ?", payment.ClientID).Error; err != nil {
		return nil, err
	}

	var booking models.Booking
	if err := database.DB.First(&booking, "id = ?", refund.BookingID).Error; err != nil {
		return nil, err
	}

	detail := map[string]interface{}{
		"refund": map[string]interface{}{
			"id":               refund.ID,
			"booking_id":       refund.BookingID,
			"payment_id":       refund.PaymentID,
			"amount":           refund.Amount,
			"fee_deducted":     refund.FeeDeducted,
			"reason":           refund.Reason,
			"status":           refund.Status,
			"rejection_reason": refund.RejectionReason,
			"created_at":       refund.CreatedAt,
			"updated_at":       refund.UpdatedAt,
		},
		"client": map[string]interface{}{
			"full_name": client.FullName,
			"email":     client.Email,
		},
		"payment": map[string]interface{}{
			"id":                 payment.ID,
			"amount":             payment.Amount,
			"status":             payment.Status,
			"provider":           payment.Provider,
			"provider_reference": payment.ProviderReference,
		},
		"booking": map[string]interface{}{
			"id":             booking.ID,
			"service_id":     booking.ServiceID,
			"scheduled_date": booking.ScheduledDate,
			"status":         booking.Status,
			"total_price":    booking.TotalPrice,
		},
	}

	return detail, nil
}

func ApproveAdminRefund(refundID, notes, adminID string) error {
	rid, err := uuid.Parse(refundID)
	if err != nil {
		return errors.New("invalid refund id")
	}

	tx := database.DB.Begin()
	if tx.Error != nil {
		return tx.Error
	}

	var refund models.Refund
	if err := tx.First(&refund, "id = ?", rid).Error; err != nil {
		tx.Rollback()
		return err
	}
	if refund.Status != "pending" {
		tx.Rollback()
		return errors.New("only pending refunds can be approved")
	}

	var payment models.Payment
	if err := tx.First(&payment, "id = ?", refund.PaymentID).Error; err != nil {
		tx.Rollback()
		return err
	}
	if payment.Provider != "stripe" {
		if payment.ProviderReference == nil || strings.TrimSpace(*payment.ProviderReference) == "" {
			tx.Rollback()
			return errors.New("payment provider reference is required to process a refund")
		}
	}

	if err := performProviderRefund(payment, refund.Amount); err != nil {
		tx.Rollback()
		return err
	}

	refund.Status = "processed"
	if err := tx.Save(&refund).Error; err != nil {
		tx.Rollback()
		return err
	}

	if refund.Amount >= payment.Amount {
		payment.Status = "refunded"
		if err := tx.Save(&payment).Error; err != nil {
			tx.Rollback()
			return err
		}
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	_ = DispatchNotification(DispatchParams{
		UserID:    payment.ClientID.String(),
		EventType: models.EventAdminMessage,
		Title:     "Refund approved",
		Body:      fmt.Sprintf("Your refund request has been approved for %d.", refund.Amount),
		Data: map[string]interface{}{
			"refund_id": refund.ID,
			"notes":     notes,
			"admin_id":  adminID,
		},
	}, nil)

	return nil
}

func RejectAdminRefund(refundID, reason, adminID string) error {
	rid, err := uuid.Parse(refundID)
	if err != nil {
		return errors.New("invalid refund id")
	}

	tx := database.DB.Begin()
	if tx.Error != nil {
		return tx.Error
	}

	var refund models.Refund
	if err := tx.First(&refund, "id = ?", rid).Error; err != nil {
		tx.Rollback()
		return err
	}
	if refund.Status != "pending" {
		tx.Rollback()
		return errors.New("only pending refunds can be rejected")
	}

	refund.Status = "rejected"
	refund.RejectionReason = &reason
	if err := tx.Save(&refund).Error; err != nil {
		tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	var payment models.Payment
	if err := database.DB.First(&payment, "id = ?", refund.PaymentID).Error; err != nil {
		return nil
	}

	_ = DispatchNotification(DispatchParams{
		UserID:    payment.ClientID.String(),
		EventType: models.EventRefundRejected,
		Title:     "Refund rejected",
		Body:      fmt.Sprintf("Your refund request was rejected: %s", reason),
		Data: map[string]interface{}{
			"refund_id": refund.ID,
			"admin_id":  adminID,
		},
	}, nil)

	return nil
}

func performProviderRefund(payment models.Payment, amount int64) error {
	if amount <= 0 {
		return errors.New("refund amount must be greater than zero")
	}

	if payment.Provider == "stripe" {
		if config.App.StripeSecretKey == "" {
			return nil
		}
		ref := ""
		if payment.StripePaymentIntentID != nil {
			ref = strings.TrimSpace(*payment.StripePaymentIntentID)
		}
		if ref == "" && payment.ProviderReference != nil {
			ref = strings.TrimSpace(*payment.ProviderReference)
		}
		if ref == "" {
			return errors.New("missing stripe payment intent reference")
		}
		_, err := CreateStripeRefund(ref, amount, config.App.StripeCurrency, map[string]string{"source": "booking_refund"})
		return err
	}

	providerReference := ""
	if payment.ProviderReference != nil {
		providerReference = strings.TrimSpace(*payment.ProviderReference)
	}
	if providerReference == "" {
		return errors.New("missing provider reference")
	}
	// TODO: integrate real Flutterwave/Paystack refund API using provider_reference.
	return nil
}
