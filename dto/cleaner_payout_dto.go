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
	// PayoutSchedule / AutoPayoutEnabled mirror the admin platform settings
	// as-is, in case the app wants to build its own copy. PayoutTimingMessage
	// is a ready-to-display, plain-English explanation of when THIS
	// withdrawal will actually arrive, computed server-side so the wording
	// (and the underlying schedule logic) only has to live in one place.
	PayoutSchedule      string `json:"payout_schedule"`
	AutoPayoutEnabled   bool   `json:"auto_payout_enabled"`
	PayoutTimingMessage string `json:"payout_timing_message"`
}

// RequestPayoutResponse confirms a withdrawal request was accepted and is
// now awaiting admin review.
type RequestPayoutResponse struct {
	PayoutID string `json:"payout_id"`
	Amount   int64  `json:"amount"`
	Status   string `json:"status"`
}

// UpsertBankAccountRequest is the body for saving or editing a cleaner's
// payout account. AccountNumber is the IBAN for European accounts (the
// primary market per platform settings) — kept as a generic "account
// number" field name so the same endpoint/validation can extend to other
// countries' formats later without a breaking rename.
type UpsertBankAccountRequest struct {
	AccountHolderName string `json:"account_holder_name" binding:"required,min=2,max=255"`
	AccountNumber     string `json:"account_number" binding:"required,min=4,max=64"`
	BankName          string `json:"bank_name" binding:"required,min=2,max=255"`
	// Country is an ISO 3166-1 alpha-2 code (e.g. "DE"). Optional — defaults
	// to the platform's home country when omitted.
	Country string `json:"country" binding:"omitempty,len=2"`
}

// BankAccountResult confirms a bank account was validated and saved.
type BankAccountResult struct {
	Verified bool               `json:"verified"`
	Account  *BankDetailSummary `json:"account"`
}
