package services

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// selfRequestedStatuses are the statuses of a cleaner-initiated withdrawal
// that are still "in flight" — money already earmarked but not yet paid or
// rejected.
var selfRequestedStatuses = []string{"pending", "processing"}

// maskAccountNumber matches the masking convention already used in
// GetCleanerProfile (services/cleaner_profile_service.go) — only the last 4
// digits are ever shown; the full account number never leaves the backend
// once saved.
func maskAccountNumber(acc string) string {
	if len(acc) >= 4 {
		return "****" + acc[len(acc)-4:]
	}
	return "****" + acc
}

// GetCleanerAvailableForWithdrawal returns how much a cleaner can withdraw
// right now: their net earnings on completed jobs that haven't been bundled
// into any payout yet, minus anything already reserved by a withdrawal
// request they've submitted but that hasn't been paid or rejected yet.
//
// The base figure (calculateCleanNetBalance) already excludes bookings tied
// to a "system"-sourced payout via SQL JSON_CONTAINS on booking_ids. A
// cleaner-requested withdrawal has booking_ids = "[]" (it's a direct wallet
// debit, not tied to specific jobs), so it never matches that exclusion —
// which is exactly why it needs a separate, explicit subtraction here.
func GetCleanerAvailableForWithdrawal(cleanerID uuid.UUID) (int64, error) {
	base, err := calculateCleanNetBalance(cleanerID, []string{"COMPLETED", "REVIEWED"}, "captured", true)
	if err != nil {
		return 0, err
	}

	var reserved sql.NullInt64
	if err := database.DB.Table("payouts").
		Select("SUM(net_amount) as total").
		Where("cleaner_id = ? AND source = ? AND status IN ? AND deleted_at IS NULL", cleanerID, "cleaner_request", selfRequestedStatuses).
		Scan(&reserved).Error; err != nil {
		return 0, err
	}

	available := base
	if reserved.Valid {
		available -= reserved.Int64
	}
	if available < 0 {
		available = 0
	}
	return available, nil
}

// GetPayoutWithdrawalInfo returns everything the "request a withdrawal"
// screen needs in one call.
func GetPayoutWithdrawalInfo(cleanerID uuid.UUID) (*dto.PayoutWithdrawalInfoResponse, error) {
	settings, err := GetPlatformSettings()
	if err != nil {
		return nil, fmt.Errorf("loading platform settings: %w", err)
	}
	minAmount := settings.MinimumPayoutAmount
	if minAmount < 0 {
		minAmount = 0
	}

	available, err := GetCleanerAvailableForWithdrawal(cleanerID)
	if err != nil {
		return nil, err
	}

	var pendingCount int64
	if err := database.DB.Model(&models.Payout{}).
		Where("cleaner_id = ? AND source = ? AND status IN ?", cleanerID, "cleaner_request", selfRequestedStatuses).
		Count(&pendingCount).Error; err != nil {
		return nil, err
	}

	resp := &dto.PayoutWithdrawalInfoResponse{
		AvailableBalance:  available,
		MinimumWithdrawal: minAmount,
		Currency:          settings.Currency,
		HasPendingRequest: pendingCount > 0,
	}

	if pendingCount > 0 {
		var pending models.Payout
		if err := database.DB.Where("cleaner_id = ? AND source = ? AND status IN ?", cleanerID, "cleaner_request", selfRequestedStatuses).
			Order("created_at desc").First(&pending).Error; err == nil {
			id := pending.ID.String()
			resp.PendingPayoutID = &id
		}
	}

	var bank models.BankDetail
	if err := database.DB.Where("cleaner_id = ?", cleanerID).First(&bank).Error; err == nil {
		resp.HasBankDetail = true
		resp.BankDetail = &dto.BankDetailSummary{
			BankName:    bank.BankName,
			AccountName: bank.AccountName,
			AccountMask: maskAccountNumber(bank.AccountNumber),
		}
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	return resp, nil
}

// RequestCleanerPayout is the entry point for a cleaner explicitly asking to
// withdraw a chosen amount from their available balance. It never marks
// anything paid itself — it only ever creates a "pending" Payout, which then
// flows through the exact same admin review pipeline
// (ListAdminPayouts / ReleaseAdminPayout / HoldAdminPayout) as
// system-aggregated payouts. Money only actually moves once an admin
// releases it.
func RequestCleanerPayout(cleanerID uuid.UUID, amount int64) (*dto.RequestPayoutResponse, error) {
	if amount <= 0 {
		return nil, errors.New("withdrawal amount must be greater than zero")
	}

	settings, err := GetPlatformSettings()
	if err != nil {
		return nil, fmt.Errorf("loading platform settings: %w", err)
	}
	minAmount := settings.MinimumPayoutAmount
	if minAmount < 0 {
		minAmount = 0
	}
	if amount < minAmount {
		return nil, fmt.Errorf("minimum withdrawal amount is %d", minAmount)
	}

	// Bank details must exist before a payout can be created at all —
	// SnapshotBankDetail below would fail anyway, but checking first gives
	// a much clearer error message than a generic "record not found".
	var bank models.BankDetail
	if err := database.DB.Where("cleaner_id = ?", cleanerID).First(&bank).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("add your bank account details before requesting a withdrawal")
		}
		return nil, err
	}

	var payout models.Payout
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		// Lock this cleaner's payout rows for the duration of the
		// transaction so two concurrent withdrawal requests (e.g. a
		// double-tap, or a retried request) can't both pass these checks
		// against the same money.
		var existingPending int64
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Model(&models.Payout{}).
			Where("cleaner_id = ? AND source = ? AND status IN ?", cleanerID, "cleaner_request", selfRequestedStatuses).
			Count(&existingPending).Error; err != nil {
			return err
		}
		if existingPending > 0 {
			return errors.New("you already have a withdrawal request being processed")
		}

		base, err := calculateCleanNetBalance(cleanerID, []string{"COMPLETED", "REVIEWED"}, "captured", true)
		if err != nil {
			return err
		}
		if amount > base {
			return errors.New("requested amount exceeds your available balance")
		}

		snapshot, err := SnapshotBankDetail(cleanerID.String(), tx)
		if err != nil {
			return fmt.Errorf("snapshotting bank details: %w", err)
		}

		now := time.Now()
		payout = models.Payout{
			CleanerID:          cleanerID,
			Amount:             amount,
			NetAmount:          amount,
			FeeDeducted:        0,
			Status:             "pending",
			Source:             "cleaner_request",
			Provider:           "bank",
			BankDetailSnapshot: snapshot,
			BookingIDs:         "[]",
			PeriodStart:        now,
			PeriodEnd:          now,
		}
		return tx.Create(&payout).Error
	})
	if err != nil {
		return nil, err
	}

	_ = DispatchNotification(DispatchParams{
		UserID:    cleanerID.String(),
		EventType: models.EventPayoutRequested,
		Title:     "Withdrawal requested",
		Body:      "Your withdrawal request has been submitted and is being reviewed.",
		Data: map[string]interface{}{
			"payout_id": payout.ID,
			"amount":    payout.Amount,
		},
	}, nil)

	return &dto.RequestPayoutResponse{
		PayoutID: payout.ID.String(),
		Amount:   payout.Amount,
		Status:   payout.Status,
	}, nil
}
