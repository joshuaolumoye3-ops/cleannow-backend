package dto

// AdminDisputeListQuery parses admin dispute list query params.
// For now these are expected to come from JSON body bindings by admin controllers.
type AdminDisputeListQuery struct {
	Status       string `json:"status" binding:"omitempty,oneof=open resolved under_review"`
	BookingID    string `json:"booking_id" binding:"omitempty,uuid4"`
	RaisedByRole string `json:"raised_by_role" binding:"omitempty,oneof=client cleaner"`
	Offset       int    `json:"offset" binding:"omitempty,min=0"`
	Limit        int    `json:"limit" binding:"omitempty,min=1,max=100"`
}

// AdminResolveDisputeRequest contains admin dispute resolution details.
type AdminResolveDisputeRequest struct {
	Outcome      string  `json:"outcome" binding:"required,oneof=refund payout no_action"`
	Notes        *string `json:"notes" binding:"omitempty,max=1000"`
	RefundAmount int64   `json:"refund_amount" binding:"omitempty,min=0"`
	PayoutAmount int64   `json:"payout_amount" binding:"omitempty,min=0"`
}

// AdminCleanerListQuery contains query params for the cleaner list.
type AdminCleanerListQuery struct {
	Status string `form:"status" binding:"omitempty,oneof=pending_review approved rejected suspended"`
	Search string `form:"search" binding:"omitempty,max=255"`
	Offset int    `form:"offset" binding:"omitempty,min=0"`
	Limit  int    `form:"limit" binding:"omitempty,min=1,max=100"`
}

// AdminRejectCleanerRequest contains a rejection reason.
type AdminRejectCleanerRequest struct {
	Reason string `json:"reason" binding:"required,max=1000"`
}

// AdminSuspendCleanerRequest contains a suspension reason.
type AdminSuspendCleanerRequest struct {
	Reason string `json:"reason" binding:"required,max=1000"`
}

// AdminAdjustCommissionRequest updates a cleaner commission rule.
type AdminAdjustCommissionRequest struct {
	Rate     float64 `json:"rate" binding:"required,gt=0,lt=1"`
	TierName *string `json:"tier_name" binding:"omitempty,max=128"`
}
