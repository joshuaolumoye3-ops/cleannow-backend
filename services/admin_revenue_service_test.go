package services

import "testing"

func TestResolveRevenueAmountUsesPaymentAmountForEligiblePayments(t *testing.T) {
	paymentAmount := int64(2500)
	got := resolveRevenueAmount(1800, &paymentAmount, "captured")
	if got != 2500 {
		t.Fatalf("expected captured payment amount to be used, got %d", got)
	}
}

func TestResolveRevenueAmountFallsBackToBookingTotalForMissingOrFailedPayments(t *testing.T) {
	got := resolveRevenueAmount(1800, nil, "failed")
	if got != 1800 {
		t.Fatalf("expected booking total fallback for failed payments, got %d", got)
	}
}
