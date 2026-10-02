package services

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
)

// EvaluateCancellation determines whether a booking may be cancelled and which fee/refund policy applies.
func EvaluateCancellation(booking *models.Booking) (canCancel bool, cancelStatus string, refundAmount int64, feeDeducted int64, reason string, err error) {
	settings, err := FetchOrCreatePlatformSettings(nil)
	if err != nil {
		return false, "", 0, 0, "failed to load cancellation settings", err
	}

	if !cancellationStatusEligible(booking.Status) {
		return false, "", 0, 0, cancellationStatusReason(booking.Status), nil
	}

	if booking.PaymentID == nil {
		return false, "", 0, 0, "no payment found to refund", nil
	}

	var payment models.Payment
	if err := database.DB.First(&payment, "id = ? AND booking_id = ? AND client_id = ?", *booking.PaymentID, booking.ID, booking.ClientID).Error; err != nil {
		return false, "", 0, 0, "failed to load booking payment", err
	}
	if err := validateCancellationPayment(payment); err != nil {
		return false, "", 0, 0, err.Error(), nil
	}

	firstCancellation, err := isFirstCancellationForClient(booking.ClientID, booking.ID)
	if err != nil {
		return false, "", 0, 0, "failed to verify first-cancellation eligibility", err
	}
	return evaluateCancellationPolicy(booking, payment.Amount, settings, time.Now(), firstCancellation)
}

func validateCancellationPayment(payment models.Payment) error {
	if payment.Provider != "stripe" {
		return fmt.Errorf("automatic cancellation refunds are only supported for Stripe payments")
	}
	if payment.Status != PaymentStatusHeld && payment.Status != PaymentStatusCaptured {
		return fmt.Errorf("booking payment is not in a refundable state")
	}
	if payment.Amount <= 0 {
		return fmt.Errorf("booking payment has no refundable amount")
	}
	return nil
}

func cancellationStatusEligible(status string) bool {
	return status == string(dto.BookingStatusPaymentHeld) || status == string(dto.BookingStatusMatching) || status == string(dto.BookingStatusConfirmed)
}

func cancellationStatusReason(status string) string {
	if status == string(dto.BookingStatusInProgress) || status == string(dto.BookingStatusCompleted) || status == string(dto.BookingStatusReviewed) {
		return "booking cannot be cancelled at this stage"
	}
	return "booking is not eligible for client cancellation"
}

func evaluateCancellationPolicy(booking *models.Booking, paidAmount int64, settings *models.PlatformSettings, now time.Time, firstCancellation bool) (canCancel bool, cancelStatus string, refundAmount int64, feeDeducted int64, reason string, err error) {
	if !cancellationStatusEligible(booking.Status) {
		return false, "", 0, 0, cancellationStatusReason(booking.Status), nil
	}
	if paidAmount <= 0 {
		return false, "", 0, 0, "booking has no refundable payment", nil
	}
	const maxCancellationWindowHours = 24 * 365 * 10
	if settings.EarlyCancellationWindowHours < 0 || settings.EarlyCancellationWindowHours > maxCancellationWindowHours ||
		settings.LateCancellationWindowHours < 0 || settings.LateCancellationWindowHours > maxCancellationWindowHours {
		return false, "", 0, 0, "cancellation window settings are outside the supported range", nil
	}

	businessLocation := businessLocationFor(settings)
	timeOfDay, err := time.Parse("15:04", strings.TrimSpace(booking.ScheduledTime))
	if err != nil {
		return false, "", 0, 0, "invalid scheduled time", err
	}
	scheduledAt := time.Date(booking.ScheduledDate.Year(), booking.ScheduledDate.Month(), booking.ScheduledDate.Day(), timeOfDay.Hour(), timeOfDay.Minute(), 0, 0, businessLocation)
	timeUntil := scheduledAt.Sub(now)

	if settings.WaiveFirstCancellation && firstCancellation {
		return true, string(dto.BookingStatusCancelledFullRefund), paidAmount, 0, "first cancellation fee waived", nil
	}

	earlyFeeAmount, err := parseCancellationFeeAmountStrict(settings.EarlyCancellationFeeAmount)
	if err != nil {
		return false, "", 0, 0, "invalid early cancellation fee setting", err
	}
	lateFeeAmount, err := parseCancellationFeeAmountStrict(settings.LateCancellationFeeAmount)
	if err != nil {
		return false, "", 0, 0, "invalid late cancellation fee setting", err
	}

	earlyWindow := time.Duration(settings.EarlyCancellationWindowHours) * time.Hour
	lateWindow := time.Duration(settings.LateCancellationWindowHours) * time.Hour
	if lateWindow > earlyWindow {
		switch {
		case timeUntil <= earlyWindow:
			feeDeducted = earlyFeeAmount
		case timeUntil > lateWindow:
			feeDeducted = lateFeeAmount
		}
	} else {
		switch {
		case timeUntil <= lateWindow:
			feeDeducted = lateFeeAmount
		case timeUntil <= earlyWindow:
			feeDeducted = earlyFeeAmount
		}
	}
	if feeDeducted > paidAmount {
		feeDeducted = paidAmount
	}
	refundAmount = paidAmount - feeDeducted
	status := string(dto.BookingStatusCancelledFullRefund)
	if feeDeducted > 0 {
		status = string(dto.BookingStatusCancelledWithFee)
	}
	return true, status, refundAmount, feeDeducted, fmt.Sprintf("cancellation fee of %d applied", feeDeducted), nil
}

func isFirstCancellationForClient(clientID, bookingID uuid.UUID) (bool, error) {
	var count int64
	err := database.DB.Model(&models.Booking{}).
		Where("client_id = ?", clientID).
		Where("id != ?", bookingID).
		Where("status IN ?", []string{string(dto.BookingStatusCancelledFullRefund), string(dto.BookingStatusCancelledWithFee)}).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count == 0, nil
}

// parseCancellationFeeAmount parses a currency string from platform settings
// (e.g. "20.00") into the app's internal amount representation.
//
// NOTE: amounts throughout this codebase (Booking.TotalPrice, Payment.Amount,
// Refund.Amount, etc.) are stored as WHOLE major currency units (150 means
// €150.00) — see toStripeSmallestUnit's doc comment in stripe_payment_service.go,
// which only multiplies by 100 at the point of calling Stripe. This function
// previously also multiplied by 100 here, effectively double-converting and
// treating "20.00" (meant as €20) as 2000 — vastly larger than most booking
// totals, which silently zeroed out every late-cancellation fee (the refund
// clamps to 0 once feeDeducted exceeds total_price). Do not multiply by 100 here.
func parseCancellationFeeAmount(amount string) int64 {
	parsed, err := parseCancellationFeeAmountStrict(amount)
	if err != nil {
		return 0
	}
	return parsed
}

func parseCancellationFeeAmountStrict(amount string) (int64, error) {
	normalized := strings.TrimSpace(amount)
	if normalized == "" {
		return 0, nil
	}
	parsed, err := strconv.ParseFloat(normalized, 64)
	if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) || parsed < 0 || parsed > 1_000_000_000 {
		return 0, fmt.Errorf("amount must be finite, non-negative, and no greater than 1000000000")
	}
	return int64(parsed + 0.5), nil
}

func combineScheduledDateTime(date time.Time, scheduledTime string) (time.Time, error) {
	parsed, err := time.Parse("15:04", scheduledTime)
	if err != nil {
		return time.Time{}, err
	}
	return time.Date(date.Year(), date.Month(), date.Day(), parsed.Hour(), parsed.Minute(), 0, 0, time.Local), nil
}
