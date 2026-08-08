package services

import (
	"math"
	"strconv"
	"strings"
)

// parseSettingsAmount parses a currency string from platform settings (e.g.
// "10.00") into the app's internal amount representation: whole major
// currency units (10.00 -> 10), matching Booking.TotalPrice, Payment.Amount,
// Refund.Amount, Payout.Amount, etc. See the doc comment on
// parseCancellationFeeAmount (cancellation_policy_service.go) for why this
// must NOT multiply by 100 — that conversion only happens once, at the
// point of actually calling Stripe (toStripeSmallestUnit).
func parseSettingsAmount(amount string) int64 {
	normalized := strings.TrimSpace(amount)
	if normalized == "" {
		return 0
	}
	parsed, err := strconv.ParseFloat(normalized, 64)
	if err != nil {
		return 0
	}
	if parsed < 0 {
		return 0
	}
	return int64(math.Round(parsed))
}
