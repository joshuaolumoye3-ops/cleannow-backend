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

// EvaluateCancellation determines whether a booking may be cancelled and which status it should use.
// The policy is intentionally simple here; a real product would make this configurable.
func EvaluateCancellation(booking *models.Booking) (canCancel bool, cancelStatus string, refundAmount int64, feeDeducted int64, reason string, err error) {
	if booking.Status == string(dto.BookingStatusInProgress) || booking.Status == string(dto.BookingStatusCompleted) || booking.Status == string(dto.BookingStatusReviewed) {
		return false, "", 0, 0, "booking cannot be cancelled at this stage", nil
	}

	if booking.Status != string(dto.BookingStatusPaymentHeld) && booking.Status != string(dto.BookingStatusMatching) && booking.Status != string(dto.BookingStatusConfirmed) {
		return false, "", 0, 0, "booking is not eligible for client cancellation", nil
	}

	scheduledAt, err := combineScheduledDateTime(booking.ScheduledDate, booking.ScheduledTime)
	if err != nil {
		return false, "", 0, 0, "invalid scheduled time", err
	}

	timeUntil := scheduledAt.Sub(time.Now())
	settings, err := FetchOrCreatePlatformSettings(nil)
	if err != nil {
		return false, "", 0, 0, "failed to load cancellation settings", err
	}

	fullRefundHours := resolveCancellationWindowHours(settings.CancellationFullRefundHours, settings.EarlyCancellationWindowHours, settings.FreeCancellationWindowHours, 24)
	earlyWindowHours := resolveCancellationWindowHours(settings.EarlyCancellationWindowHours, settings.FreeCancellationWindowHours, settings.CancellationFullRefundHours, fullRefundHours)
	lateWindowHours := resolveCancellationWindowHours(settings.LateCancellationWindowHours, earlyWindowHours, fullRefundHours, 6)
	if lateWindowHours > earlyWindowHours {
		lateWindowHours = earlyWindowHours
	}

	if settings.WaiveFirstCancellation && isFirstCancellationForClient(booking.ClientID, booking.ID) {
		return true, string(dto.BookingStatusCancelledFullRefund), booking.TotalPrice, 0,
			"full refund - waived first cancellation fee", nil
	}

	fullRefundCutoff := time.Duration(fullRefundHours) * time.Hour
	if timeUntil > fullRefundCutoff {
		return true, string(dto.BookingStatusCancelledFullRefund), booking.TotalPrice, 0,
			fmt.Sprintf("full refund - cancelled >%dh before scheduled time", fullRefundHours), nil
	}

	earlyFeeAmount := parseCancellationFeeAmount(settings.EarlyCancellationFeeAmount)
	lateFeeAmount := parseCancellationFeeAmount(settings.LateCancellationFeeAmount)
	if earlyFeeAmount < 0 {
		earlyFeeAmount = 0
	}
	if lateFeeAmount < 0 {
		lateFeeAmount = 0
	}

	if timeUntil > time.Duration(lateWindowHours)*time.Hour {
		feeDeducted = earlyFeeAmount
	} else {
		feeDeducted = lateFeeAmount
	}
	if feeDeducted <= 0 && settings.CancellationLateFeePercent > 0 {
		feeDeducted = int64(math.Round(float64(booking.TotalPrice) * settings.CancellationLateFeePercent))
	}
	if feeDeducted < 0 {
		feeDeducted = 0
	}
	refundAmount = booking.TotalPrice - feeDeducted
	if refundAmount < 0 {
		refundAmount = 0
	}
	return true, string(dto.BookingStatusCancelledWithFee), refundAmount, feeDeducted,
		fmt.Sprintf("partial refund - cancelled within %dh of scheduled time", earlyWindowHours), nil
}

func isFirstCancellationForClient(clientID, bookingID uuid.UUID) bool {
	var count int64
	err := database.DB.Model(&models.Booking{}).
		Where("client_id = ?", clientID).
		Where("id != ?", bookingID).
		Where("status IN ?", []string{string(dto.BookingStatusCancelledFullRefund), string(dto.BookingStatusCancelledWithFee), string(dto.BookingStatusBookingExpired)}).
		Count(&count).Error
	return err == nil && count == 0
}

func resolveCancellationWindowHours(primary, fallbackOne, fallbackTwo, defaultValue int) int {
	if primary > 0 {
		return primary
	}
	if fallbackOne > 0 {
		return fallbackOne
	}
	if fallbackTwo > 0 {
		return fallbackTwo
	}
	return defaultValue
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
	normalized := strings.TrimSpace(amount)
	if normalized == "" {
		return 0
	}
	parsed, err := strconv.ParseFloat(normalized, 64)
	if err != nil {
		return 0
	}
	return int64(math.Round(parsed))
}

func combineScheduledDateTime(date time.Time, scheduledTime string) (time.Time, error) {
	parsed, err := time.Parse("15:04", scheduledTime)
	if err != nil {
		return time.Time{}, err
	}
	return time.Date(date.Year(), date.Month(), date.Day(), parsed.Hour(), parsed.Minute(), 0, 0, time.Local), nil
}
