package dto

import "time"

// Booking request and response DTOs.
type CreateBookingRequest struct {
	ServiceID     string                `json:"service_id" binding:"required"`
	AddressID     string                `json:"address_id" binding:"required"`
	ScheduledDate string                `json:"scheduled_date" binding:"required"`
	ScheduledTime string                `json:"scheduled_time" binding:"required"`
	Extras        []BookingExtraRequest `json:"extras"`
	Frequency     string                `json:"frequency"`
	DayOfWeek     *int                  `json:"day_of_week" binding:"omitempty,gte=0,lte=6"`
	CustomDates   []string              `json:"custom_dates"`
	Notes         *string               `json:"notes"`
	Rooms         int                   `json:"rooms" binding:"omitempty,min=1"`
	// IsExpress requests same/rush-turnaround service. When true and the
	// platform's express_job_surcharge setting is enabled, the admin-
	// configured express_job_surcharge_amount is added to the total price.
	IsExpress bool `json:"is_express"`
	// SecondDayOfWeek: only meaningful for recurring bookings. When set,
	// the series runs twice a week — once on the weekday derived from
	// ScheduledDate, once on this weekday (0=Sunday..6=Saturday).
	SecondDayOfWeek *int `json:"second_day_of_week" binding:"omitempty,gte=0,lte=6"`
	// AutoFundEnabled: only meaningful for recurring bookings. When true,
	// the platform automatically charges the client's saved card ahead of
	// each future occurrence instead of requiring a manual "pay now" per
	// occurrence.
	AutoFundEnabled bool `json:"auto_fund_enabled"`
	// AutoFundLeadHours: how far ahead of the scheduled time to attempt
	// the automatic charge. Only 24 (the night before) or 2 (last-minute)
	// are accepted; defaults to 24 when omitted.
	AutoFundLeadHours int `json:"auto_fund_lead_hours" binding:"omitempty,oneof=2 24"`
	// New optional flags supplied by the client
	BringOwnSupplies   bool   `json:"bring_own_supplies"`
	PreferredTime      string `json:"preferred_time" binding:"omitempty,len=5"`
	PreferredStartTime string `json:"preferred_start_time" binding:"omitempty,len=5"`
	SessionHours       int    `json:"session_hours" binding:"omitempty,min=1,max=24"`
}

type BookingExtraRequest struct {
	ServiceExtraID string `json:"service_extra_id" binding:"required,uuid4"`
	Quantity       int    `json:"quantity" binding:"required,min=1"`
}

type CalculatePriceResponse struct {
	BasePrice     int64 `json:"base_price"`
	ExtrasTotal   int64 `json:"extras_total"`
	PromoDiscount int64 `json:"promo_discount"`
	TotalPrice    int64 `json:"total_price"`
}

type ApplyPromoRequest struct {
	PromoCode string `json:"promo_code" binding:"required"`
}

type PayBookingRequest struct {
	PaymentMethodID string `json:"payment_method_id" binding:"required,uuid4"`
}

// InitiatePaymentResponse describes the outcome of trying to collect payment
// for a booking. Exactly one of two things happens:
//   - Charged=true: the client had a card on file and Stripe charged it
//     off-session server-to-server; no redirect needed.
//   - CheckoutURL is set: the client must be redirected to Stripe's hosted
//     Checkout page to enter/confirm a card. Nothing is charged and the
//     booking is NOT funded until Stripe's webhook confirms it.
type InitiatePaymentResponse struct {
	BookingID     string  `json:"booking_id"`
	PaymentStatus string  `json:"payment_status"` // "paid" | "requires_checkout"
	Charged       bool    `json:"charged"`
	CheckoutURL   *string `json:"checkout_url,omitempty"`
}

// CreateBookingResponse is returned from POST /api/v1/bookings and POST
// /api/v1/bookings/:id/pay. It carries the booking itself plus payment
// outcome so the frontend knows whether to redirect the user to Stripe
// Checkout (CheckoutURL present) or the booking was paid immediately
// (Charged=true, using a previously saved card).
type CreateBookingResponse struct {
	BookingDetailResponse
	PaymentStatus string  `json:"payment_status"`
	Charged       bool    `json:"charged"`
	CheckoutURL   *string `json:"checkout_url,omitempty"`
}

type CancelBookingRequest struct {
	Reason string `json:"reason" binding:"required"`
}

// ModifyBookingRequest supports changing date/time/address and/or adding new
// extras to an existing booking. Extras already on the booking are never
// removed or duplicated by this request — AddExtras only appends extras that
// aren't already attached.
type ModifyBookingRequest struct {
	ScheduledDate *string               `json:"scheduled_date" binding:"omitempty,datetime=2006-01-02"`
	ScheduledTime *string               `json:"scheduled_time"`
	AddressID     *string               `json:"address_id" binding:"omitempty,uuid4"`
	CustomDates   []string              `json:"custom_dates"`
	AddExtras     []BookingExtraRequest `json:"add_extras,omitempty" binding:"omitempty,dive"`
}

type ReviewBookingRequest struct {
	Rating  int     `json:"rating" binding:"required,min=1,max=5"`
	Comment *string `json:"comment"`
}

type BookingListItem struct {
	ID                 string   `json:"id"`
	ServiceName        string   `json:"service_name"`
	DeutschServiceName *string  `json:"deutsch_service_name,omitempty"`
	ScheduledDate      string   `json:"scheduled_date"`
	ScheduledTime      string   `json:"scheduled_time"`
	Status             string   `json:"status"`
	TotalPrice         int64    `json:"total_price"`
	CustomDates        []string `json:"custom_dates,omitempty"`
	CleanerName        string   `json:"cleaner_name,omitempty"`
	RecurringSeriesID  *string  `json:"recurring_series_id,omitempty"`
}

type BookingCleanerSummary struct {
	ID                 string  `json:"id"`
	FullName           string  `json:"full_name"`
	ProfilePhotoURL    *string `json:"profile_photo_url,omitempty"`
	AverageRating      float64 `json:"average_rating"`
	TotalJobsCompleted int64   `json:"total_jobs_completed"`
	ResponseRate       int     `json:"response_rate"`
	Status             string  `json:"status"`
}

type BookingDetailResponse struct {
	ID                        string          `json:"id"`
	Status                    string          `json:"status"`
	ServiceName               string          `json:"service_name"`
	DeutschServiceName        *string         `json:"deutsch_service_name,omitempty"`
	DeutschServiceDescription *string         `json:"deutsch_service_description,omitempty"`
	Address                   AddressResponse `json:"address"`
	ScheduledDate             string          `json:"scheduled_date"`
	ScheduledTime             string          `json:"scheduled_time"`
	Frequency                 string          `json:"frequency"`
	CustomDates               []string        `json:"custom_dates,omitempty"`
	// CustomDateStatuses lists each date in a custom booking series along
	// with the underlying booking id and a small display status so clients
	// and cleaners can show per-occurrence payment/state information.
	CustomDateStatuses []CustomDateStatus     `json:"custom_date_statuses,omitempty"`
	Notes              *string                `json:"notes,omitempty"`
	BasePrice          int64                  `json:"base_price"`
	ExtrasTotal        int64                  `json:"extras_total"`
	PromoDiscount      int64                  `json:"promo_discount"`
	TotalPrice         int64                  `json:"total_price"`
	Extras             []BookingExtraResponse `json:"extras"`
	PaymentID          *string                `json:"payment_id,omitempty"`
	RecurringSeriesID  *string                `json:"recurring_series_id,omitempty"`
	// cleaner_id kept for backward compatibility — prefer `cleaner` going forward.
	CleanerID *string `json:"cleaner_id,omitempty"`
	// Always present once a cleaner is matched; nil (→ omitted) while unassigned.
	Cleaner *BookingCleanerSummary `json:"cleaner,omitempty"`
	// Auto-fund metadata for recurring bookings. The client sees this in the
	// booking detail when a future date is still unpaid and will be charged
	// automatically before the cleaning starts.
	AutoFundEnabled    bool   `json:"auto_fund_enabled,omitempty"`
	AutoFundLeadHours  int    `json:"auto_fund_lead_hours,omitempty"`
	BringOwnSupplies   bool   `json:"bring_own_supplies,omitempty"`
	PreferredStartTime string `json:"preferred_start_time,omitempty"`
	SessionHours       int    `json:"session_hours,omitempty"`
}

type CustomDateStatus struct {
	BookingID     string `json:"booking_id"`
	Date          string `json:"date"`
	Status        string `json:"status"`
	DisplayStatus string `json:"display_status"`
	Paid          bool   `json:"paid"`
}

type BookingExtraResponse struct {
	ID               string  `json:"id"`
	ServiceExtraID   string  `json:"service_extra_id"`
	Name             string  `json:"name"`
	DeutschExtraName *string `json:"deutsch_extra_name,omitempty"`
	Quantity         int     `json:"quantity"`
	PriceAtBooking   int64   `json:"price_at_booking"`
}

// BookingExtraOptionItem represents one line in the "extras catalog" for a
// booking's service — either already attached to the booking (Added=true,
// locked/non-removable in the client) or available to add (Added=false).
type BookingExtraOptionItem struct {
	ServiceExtraID string `json:"service_extra_id"`
	Name           string `json:"name"`
	Price          int64  `json:"price"`
	Added          bool   `json:"added"`
	Quantity       int    `json:"quantity,omitempty"`
}

type BookingAvailableExtrasResponse struct {
	BookingID string                   `json:"booking_id"`
	ServiceID string                   `json:"service_id"`
	Extras    []BookingExtraOptionItem `json:"extras"`
}

type BookingTrackingResponse struct {
	Trackable bool     `json:"trackable"`
	Reason    string   `json:"reason"`
	Lat       *float64 `json:"lat,omitempty"`
	Lng       *float64 `json:"lng,omitempty"`
}

type BookingPaginationMeta struct {
	Total      int64 `json:"total"`
	Page       int   `json:"page"`
	Limit      int   `json:"limit"`
	TotalPages int   `json:"total_pages"`
}

type BookingListResponse struct {
	Items []BookingListItem     `json:"items"`
	Meta  BookingPaginationMeta `json:"meta"`
}

type BookingStatus string

const (
	BookingStatusDraft               BookingStatus = "DRAFT"
	BookingStatusPendingPayment      BookingStatus = "PENDING_PAYMENT"
	BookingStatusPaymentHeld         BookingStatus = "PAYMENT_HELD"
	BookingStatusMatching            BookingStatus = "MATCHING"
	BookingStatusConfirmed           BookingStatus = "CONFIRMED"
	BookingStatusOnTheWay            BookingStatus = "ON_THE_WAY"
	BookingStatusInProgress          BookingStatus = "IN_PROGRESS"
	BookingStatusCompleted           BookingStatus = "COMPLETED"
	BookingStatusReviewing           BookingStatus = "REVIEWING"
	BookingStatusReviewed            BookingStatus = "REVIEWED"
	BookingStatusPaymentFailed       BookingStatus = "PAYMENT_FAILED"
	BookingStatusBookingExpired      BookingStatus = "BOOKING_EXPIRED"
	BookingStatusCancelledFullRefund BookingStatus = "CANCELLED_FULL_REFUND"
	BookingStatusCancelledWithFee    BookingStatus = "CANCELLED_WITH_FEE"
	BookingStatusUnassignedAdminEsc  BookingStatus = "UNASSIGNED_ADMIN_ESCALATION"
	BookingStatusNotified            BookingStatus = "NOTIFIED"
	BookingStatusDisputed            BookingStatus = "DISPUTED"
)

type DisputeTaskRequest struct {
	ItemKey string `json:"item_key" binding:"required"`
	Reason  string `json:"reason" binding:"required,min=3"`
}

type JobProgressPhoto struct {
	ID         string  `json:"id"`
	FileURL    string  `json:"file_url"`
	MediaType  string  `json:"media_type"`
	Note       *string `json:"note,omitempty"`
	UploadedAt string  `json:"uploaded_at"`
}

type JobProgressTask struct {
	ID            string  `json:"id"`
	Label         string  `json:"label"`
	Done          bool    `json:"done"`
	Approved      bool    `json:"approved"`
	Disputed      bool    `json:"disputed"`
	DisputeReason *string `json:"dispute_reason,omitempty"`
}

type BookingJobProgressResponse struct {
	BookingID      string             `json:"booking_id"`
	Status         string             `json:"status"`
	StartTimestamp *time.Time         `json:"start_timestamp,omitempty"`
	EndTimestamp   *time.Time         `json:"end_timestamp,omitempty"`
	Checklist      []JobProgressTask  `json:"checklist"`
	Photos         []JobProgressPhoto `json:"photos"`
}

// BookingConfigResponse is the client-facing subset of platform settings the
// booking-creation screen needs to build its own scheduling/pricing rules
// (which date range is selectable, whether recurring is offered at all,
// whether to show/charge the express surcharge) without hardcoding any of
// it — every value here is admin-configurable and can change at any time.
type BookingConfigResponse struct {
	ExpiryTimeMinutes         int    `json:"expiry_time_minutes"`
	MaxAdvanceDays            int    `json:"max_advance_days"`
	MinLeadTimeHours          int    `json:"min_lead_time_hours"`
	AllowRecurring            bool   `json:"allow_recurring"`
	AllowSameDay              bool   `json:"allow_same_day"`
	ExpressJobSurcharge       bool   `json:"express_job_surcharge"`
	ExpressJobSurchargeAmount int64  `json:"express_job_surcharge_amount"`
	EarlyCancellationWindowH  int    `json:"early_cancellation_window_hours"`
	EarlyCancellationFee      int64  `json:"early_cancellation_fee_amount"`
	FreeCancellationWindowH   int    `json:"free_cancellation_window_hours"`
	WaiveFirstCancellation    bool   `json:"waive_first_cancellation"`
	Currency                  string `json:"currency"`
}

// CancellationPreviewResponse tells the client exactly what will happen if
// they cancel THIS booking right now — computed server-side so the fee
// shown in the confirmation popup can never drift from what actually gets
// charged when they confirm.
type CancellationPreviewResponse struct {
	WaiveFirstCancellation   bool   `json:"waive_first_cancellation"`
	IsFirstCancellation      bool   `json:"is_first_cancellation"`
	EarlyCancellationWindowH int    `json:"early_cancellation_window_hours"`
	EarlyCancellationFee     int64  `json:"early_cancellation_fee_amount"`
	LateCancellationWindowH  int    `json:"late_cancellation_window_hours"`
	LateCancellationFee      int64  `json:"late_cancellation_fee_amount"`
	CanCancel                bool   `json:"can_cancel"`
	CancellationReason       string `json:"cancellation_reason,omitempty"`
	// FeeApplies / EstimatedFee reflect the actual outcome of cancelling
	// this specific booking right now, factoring in first-cancellation
	// waiver and how close the scheduled time is — use these two to decide
	// what to show/charge; the four fields above are provided for
	// building custom copy if needed.
	FeeApplies   bool   `json:"fee_applies"`
	EstimatedFee int64  `json:"estimated_fee"`
	PaidAmount   int64  `json:"paid_amount"`
	RefundAmount int64  `json:"refund_amount"`
	Currency     string `json:"currency"`
}
