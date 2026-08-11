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
// GetCleanerAvailableForWithdrawal computes what a cleaner can actually
// withdraw right now: total net earnings from completed/reviewed bookings,
// minus every payout that isn't "failed" — pending/processing/held payouts
// are reserved (already spoken for, not yet sent), and "paid" payouts are
// gone for good. Both cases must reduce availability, and — critically —
// "paid" must reduce it PERMANENTLY, not just until release.
//
// This intentionally does NOT rely on calculateCleanNetBalance's
// booking_ids-based exclusion (excludePaidPayouts=true): that exclusion
// only works for "system" payouts, which snapshot real booking IDs.
// Cleaner-initiated withdrawal requests (source="cleaner_request") store
// booking_ids as "[]" — a withdrawal is a lump-sum debit against the
// wallet, not tied to specific jobs — so JSON_CONTAINS can never match
// them, and that exclusion silently did nothing for them. The practical
// effect was the exact bug reported: releasing a cleaner-requested payout
// (marking it "paid") caused it to no longer count as "reserved" without
// ever having been excluded from the base total either, so the balance
// available for a NEW withdrawal request bounced back up to include money
// that had already been sent — a real double-payout risk with real money.
//
// The fix: compute total net earnings with NO exclusion, then subtract
// every non-failed payout's net_amount as a flat ledger total. This works
// identically for both payout sources and is correct once and for all
// regardless of whether a payout tracks specific booking IDs.
func GetCleanerAvailableForWithdrawal(cleanerID uuid.UUID) (int64, error) {
	totalNetEarned, err := calculateCleanNetBalance(cleanerID, []string{"COMPLETED", "REVIEWED"}, "captured", false)
	if err != nil {
		return 0, err
	}

	var totalPayouts sql.NullInt64
	if err := database.DB.Model(&models.Payout{}).
		Select("SUM(net_amount) as total").
		Where("cleaner_id = ? AND status != ? AND deleted_at IS NULL", cleanerID, "failed").
		Scan(&totalPayouts).Error; err != nil {
		return 0, err
	}

	available := totalNetEarned
	if totalPayouts.Valid {
		available -= totalPayouts.Int64
	}
	if available < 0 {
		available = 0
	}
	return available, nil
}

// GetPayoutWithdrawalInfo returns everything the "request a withdrawal"
// screen needs in one call.
// buildPayoutTimingMessage returns a short, plain-English explanation of
// when a withdrawal requested right now will actually reach the cleaner,
// based on the same schedule rules the payout scheduler cron enforces
// (isPayoutScheduleWindowOpen) — kept in one place so the message can never
// drift out of sync with the actual behavior.
func buildPayoutTimingMessage(settings *models.PlatformSettings, now time.Time) string {
	if !settings.AutoPayoutEnabled {
		return "Withdrawals are reviewed by our team before they're sent. You'll be notified once yours is on its way."
	}

	if isPayoutScheduleWindowOpen(settings.PayoutSchedule, now) {
		if settings.PayoutDelayHours <= 0 {
			return "You'll be paid right away."
		}
		return fmt.Sprintf("You'll usually be credited within %d hours.", settings.PayoutDelayHours)
	}

	// Weekly mode, and today isn't Friday/Saturday — tell them the next
	// eligible day rather than a vague "please wait".
	daysUntilFriday := (int(time.Friday) - int(now.Weekday()) + 7) % 7
	if daysUntilFriday == 0 {
		daysUntilFriday = 7
	}
	nextFriday := now.AddDate(0, 0, daysUntilFriday)
	return fmt.Sprintf(
		"Your withdrawal will be pending until our next payout day. You'll be credited on %s or Saturday.",
		nextFriday.Format("Monday, Jan 2"),
	)
}

func GetPayoutWithdrawalInfo(cleanerID uuid.UUID) (*dto.PayoutWithdrawalInfoResponse, error) {
	settings, err := GetPlatformSettings()
	if err != nil {
		return nil, fmt.Errorf("loading platform settings: %w", err)
	}
	// min_payout_threshold_amount (a currency string, e.g. "10.00") is the
	// real admin-configurable minimum withdrawal — NOT the legacy
	// minimum_payout_amount int field, which defaults to 0 and was
	// silently letting withdrawals of any size through.
	minAmount := parseSettingsAmount(settings.MinPayoutThresholdAmount)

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
		AvailableBalance:    available,
		MinimumWithdrawal:   minAmount,
		Currency:            settings.Currency,
		HasPendingRequest:   pendingCount > 0,
		PayoutSchedule:      settings.PayoutSchedule,
		AutoPayoutEnabled:   settings.AutoPayoutEnabled,
		PayoutTimingMessage: buildPayoutTimingMessage(settings, time.Now().In(businessLocationFor(settings))),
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
// withdraw a chosen amount from their available balance.
//
// What happens next depends on platform settings:
//   - auto_payout_enabled = false: always created "pending" and left for an
//     admin to manually review/release (ReleaseAdminPayout) — unchanged
//     from before.
//   - auto_payout_enabled = true and payout_delay_hours = 0: released
//     immediately, synchronously, in this same request — the cleaner sees
//     money moving (or a clear Stripe error) right away instead of waiting
//     for a delay window that doesn't apply to them.
//   - auto_payout_enabled = true and payout_delay_hours > 0: created
//     "pending"; the payout scheduler cron (services/payout_scheduler.go)
//     picks it up and releases it once payout_delay_hours have elapsed and
//     it falls inside the configured payout_schedule window.
//
// It never marks a payout "paid" without going through the exact same
// processPayoutTransfer path (locked row, real Stripe transfer when the
// cleaner is Stripe-connected) used by the admin manual-release and cron
// paths, so all three entry points are equally secure and auditable.
func RequestCleanerPayout(cleanerID uuid.UUID, amount int64) (*dto.RequestPayoutResponse, error) {
	if amount <= 0 {
		return nil, errors.New("withdrawal amount must be greater than zero")
	}

	settings, err := GetPlatformSettings()
	if err != nil {
		return nil, fmt.Errorf("loading platform settings: %w", err)
	}
	// min_payout_threshold_amount (a currency string, e.g. "10.00") is the
	// real admin-configurable minimum withdrawal — NOT the legacy
	// minimum_payout_amount int field, which defaults to 0 and was
	// silently letting withdrawals of any size through.
	minAmount := parseSettingsAmount(settings.MinPayoutThresholdAmount)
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
	processedImmediately := false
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

		// Same ledger calculation as GetCleanerAvailableForWithdrawal (see
		// that function's comment for why this can't rely on
		// calculateCleanNetBalance's excludePaidPayouts flag) — done here
		// against `tx`, inside the same locked transaction as the pending-
		// request check above, so a concurrent request can't race past
		// this balance check against stale data.
		totalNetEarned, err := calculateCleanNetBalance(cleanerID, []string{"COMPLETED", "REVIEWED"}, "captured", false)
		if err != nil {
			return err
		}
		var totalPayouts sql.NullInt64
		if err := tx.Model(&models.Payout{}).
			Select("SUM(net_amount) as total").
			Where("cleaner_id = ? AND status != ? AND deleted_at IS NULL", cleanerID, "failed").
			Scan(&totalPayouts).Error; err != nil {
			return err
		}
		base := totalNetEarned
		if totalPayouts.Valid {
			base -= totalPayouts.Int64
		}
		if base < 0 {
			base = 0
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
		if err := tx.Create(&payout).Error; err != nil {
			return err
		}

		if settings.AutoPayoutEnabled && settings.PayoutDelayHours <= 0 {
			if err := processPayoutTransfer(tx, &payout); err != nil {
				// Immediate processing failed (e.g. Stripe declined it, or
				// the cleaner isn't Stripe-connected yet and something in
				// the bank snapshot is off). Don't fail the whole request
				// over it — the payout row still exists as "pending" and
				// will be retried by the scheduler / can be released
				// manually by an admin. Just skip the "processed
				// immediately" flag and surface nothing to the cleaner
				// beyond the normal "requested" confirmation.
				return nil
			}
			processedImmediately = true
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	if processedImmediately {
		_ = DispatchNotification(DispatchParams{
			UserID:    cleanerID.String(),
			EventType: models.EventPayoutProcessed,
			Title:     "Payout completed",
			Body:      "Your withdrawal has been processed and sent.",
			Data: map[string]interface{}{
				"payout_id": payout.ID,
				"amount":    payout.NetAmount,
			},
		}, nil)
	} else {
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
	}

	return &dto.RequestPayoutResponse{
		PayoutID: payout.ID.String(),
		Amount:   payout.Amount,
		Status:   payout.Status,
	}, nil
}
