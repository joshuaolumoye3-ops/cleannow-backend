package services

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/cleaners/cleannow-backend/config"
	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
	"gorm.io/gorm/clause"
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

// ApproveAdminRefund processes a pending refund, actually moving money back
// to the client via the payment provider (Stripe).
//
// deductionPercent is the admin-chosen platform fee, 0-100 inclusive. It
// replaces what used to be an implicit, unconfigurable fee: the refund
// actually sent to the client is recomputed here, server-side, as
//
//	fee    = round(refund.Amount * deductionPercent / 100)
//	payout = refund.Amount - fee
//
// nil or 0 means "refund in full" — the existing default behavior, so every
// caller that doesn't pass a percentage keeps working exactly as before.
//
// Security:
//   - The refund row is locked (SELECT ... FOR UPDATE) for the duration of
//     the transaction so two concurrent "approve" calls (e.g. a retried
//     request, or an admin double-clicking) can't both process the same
//     refund and double-refund the client.
//   - The refund.Status == "pending" guard (inside the locked transaction)
//     makes this idempotent: once processed/rejected, re-approval is
//     rejected outright rather than silently re-refunding.
//   - The base amount is always refund.Amount as already persisted in the
//     database — never a client/admin-supplied amount — so a caller cannot
//     inflate the refund by passing an arbitrary number; only the
//     percentage (which can only shrink the refund) is attacker/operator
//     controlled, and it is clamped to [0,100] before use.
//   - The Stripe secret key never leaves the server; CreateStripeRefund
//     talks to api.stripe.com directly over TLS using the server-held key.
func ApproveAdminRefund(refundID, notes, adminID string, deductionPercent *float64) error {
	rid, err := uuid.Parse(refundID)
	if err != nil {
		return errors.New("invalid refund id")
	}

	pct := 0.0
	if deductionPercent != nil {
		pct = *deductionPercent
	}
	if pct < 0 || pct > 100 {
		return errors.New("deduction_percentage must be between 0 and 100")
	}

	var adminUUID *uuid.UUID
	if adminID != "" {
		if id, err := uuid.Parse(adminID); err == nil {
			adminUUID = &id
		}
	}

	tx := database.DB.Begin()
	if tx.Error != nil {
		return tx.Error
	}

	var refund models.Refund
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&refund, "id = ?", rid).Error; err != nil {
		tx.Rollback()
		return err
	}
	if refund.Status != "pending" {
		tx.Rollback()
		return errors.New("only pending refunds can be approved")
	}

	var payment models.Payment
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&payment, "id = ?", refund.PaymentID).Error; err != nil {
		tx.Rollback()
		return err
	}
	if payment.Provider != "stripe" {
		if payment.ProviderReference == nil || strings.TrimSpace(*payment.ProviderReference) == "" {
			tx.Rollback()
			return errors.New("payment provider reference is required to process a refund")
		}
	}

	// Recompute the fee/refund split server-side from the amount already
	// scoped for this refund. The requested refund.Amount (set when the
	// refund was created, e.g. from the client's cancellation window or an
	// admin's force-cancel) is the ceiling — the admin's percentage can only
	// reduce what the client receives from that, never increase it.
	baseAmount := refund.Amount
	fee := int64(math.Round(float64(baseAmount) * pct / 100))
	if fee < 0 {
		fee = 0
	}
	if fee > baseAmount {
		fee = baseAmount
	}
	payoutAmount := baseAmount - fee

	if payoutAmount <= 0 {
		tx.Rollback()
		return errors.New("computed refund amount must be greater than zero — lower the deduction percentage")
	}

	stripeRefundID, err := performProviderRefundWithReference(payment, payoutAmount)
	if err != nil {
		tx.Rollback()
		return err
	}

	now := time.Now()
	refund.Amount = payoutAmount
	refund.FeeDeducted = fee
	refund.DeductionPercent = pct
	refund.ApprovedByAdminID = adminUUID
	refund.ApprovedAt = &now
	if stripeRefundID != "" {
		refund.StripeRefundID = &stripeRefundID
	}
	refund.Status = "processed"
	if err := tx.Save(&refund).Error; err != nil {
		tx.Rollback()
		return err
	}

	if payoutAmount >= payment.Amount {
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
		Body:      fmt.Sprintf("Your refund has been approved for %d.", payoutAmount),
		Data: map[string]interface{}{
			"refund_id":         refund.ID,
			"notes":             notes,
			"admin_id":          adminID,
			"deduction_percent": pct,
			"fee_deducted":      fee,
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

// performProviderRefundWithReference issues the actual refund with the
// payment provider and returns the provider's refund ID (for Stripe) so it
// can be stored for audit/reconciliation. Returns ("", nil) for providers
// that don't have a queryable refund ID (e.g. the not-yet-implemented
// Flutterwave/Paystack path) or when Stripe isn't configured in this
// environment (local/dev), in which case the refund is recorded but no
// external call is made.
func performProviderRefundWithReference(payment models.Payment, amount int64) (string, error) {
	if amount <= 0 {
		return "", errors.New("refund amount must be greater than zero")
	}

	if payment.Provider == "stripe" {
		if config.App.StripeSecretKey == "" {
			return "", nil
		}
		ref := ""
		if payment.StripePaymentIntentID != nil {
			ref = strings.TrimSpace(*payment.StripePaymentIntentID)
		}
		if ref == "" && payment.ProviderReference != nil {
			ref = strings.TrimSpace(*payment.ProviderReference)
		}
		if ref == "" {
			return "", errors.New("missing stripe payment intent reference")
		}
		stripeRefundID, err := CreateStripeRefund(ref, amount, config.App.StripeCurrency, map[string]string{"source": "booking_refund"})
		if err != nil {
			return "", err
		}
		return stripeRefundID, nil
	}

	providerReference := ""
	if payment.ProviderReference != nil {
		providerReference = strings.TrimSpace(*payment.ProviderReference)
	}
	if providerReference == "" {
		return "", errors.New("missing provider reference")
	}
	// TODO: integrate real Flutterwave/Paystack refund API using provider_reference.
	return "", nil
}
