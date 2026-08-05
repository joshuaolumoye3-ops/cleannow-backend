package dto

// RequestPayoutRequest is the body for POST /cleaner/payouts/request.
// Amount is in the platform's minor currency unit (e.g. cents/kobo), the
// same unit used everywhere else in this codebase (Service.BasePrice,
// Booking.TotalPrice, Payment.Amount, Payout.Amount, ...).
type RequestPayoutRequest struct {
	AmountMinorUnits int64 `json:"amount" binding:"required,min=1"`
}

// BankDetailSummary is a display-safe view of a cleaner's saved bank
// account — the full account number is never sent back to the client,
// only a masked version, matching how /cleaner/profile already exposes it.
type BankDetailSummary struct {
	BankName    string `json:"bank_name"`
	AccountName string `json:"account_name"`
	AccountMask string `json:"account_mask"`
}

// PayoutWithdrawalInfoResponse powers the "request a withdrawal" screen in
// a single call: how much the cleaner can withdraw right now, the
// admin-configured minimum, their saved payout account (if any), and
// whether they already have a withdrawal being processed.
type PayoutWithdrawalInfoResponse struct {
	AvailableBalance  int64              `json:"available_balance"`
	MinimumWithdrawal int64              `json:"minimum_withdrawal_amount"`
	Currency          string             `json:"currency"`
	HasBankDetail     bool               `json:"has_bank_detail"`
	BankDetail        *BankDetailSummary `json:"bank_detail,omitempty"`
	HasPendingRequest bool               `json:"has_pending_request"`
	PendingPayoutID   *string            `json:"pending_payout_id,omitempty"`
}

// RequestPayoutResponse confirms a withdrawal request was accepted and is
// now awaiting admin review.
type RequestPayoutResponse struct {
	PayoutID string `json:"payout_id"`
	Amount   int64  `json:"amount"`
	Status   string `json:"status"`
}
