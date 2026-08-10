package dto

import "time"

// GetProfileResponse merges user and client_profile data without exposing sensitive fields.
type GetProfileResponse struct {
	ID              string    `json:"id"`
	Email           string    `json:"email"`
	FullName        string    `json:"full_name"`
	Phone           string    `json:"phone"`
	EmailVerified   bool      `json:"email_verified"`
	ProfilePhotoURL *string   `json:"profile_photo_url,omitempty"`
	PropertyType    string    `json:"property_type"`
	Bedrooms        int       `json:"bedrooms"`
	Bathrooms       int       `json:"bathrooms"`
	SizeSQM         *float64  `json:"size_sqm"`
	Notes           *string   `json:"notes"`
	OnboardingStep  int       `json:"onboarding_step"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
	TotalBookings   int64     `json:"total_bookings"`
	TotalSpent      int64     `json:"total_spent"`
	AverageRating   float64   `json:"average_rating"`
	// TotalReviewsGiven: how many bookings this client has reviewed —
	// computed live from the reviews table, never a stored counter, so it
	// can never drift out of sync.
	TotalReviewsGiven int64 `json:"total_reviews_given"`
	ProfileSet      bool      `json:"profile_set"`
}

// UpdateProfileRequest uses pointers for all fields to support partial updates.
// Only fields that are present (non-nil) will be updated; omitted fields are left unchanged.
type UpdateProfileRequest struct {
	FullName        *string  `json:"full_name"`
	Phone           *string  `json:"phone"`
	ProfilePhotoURL *string  `json:"profile_photo_url"`
	PropertyType    *string  `json:"property_type" binding:"omitempty,oneof=apartment house office other"`
	Bedrooms        *int     `json:"bedrooms" binding:"omitempty,min=0"`
	Bathrooms       *int     `json:"bathrooms" binding:"omitempty,min=0"`
	SizeSQM         *float64 `json:"size_sqm"`
	Notes           *string  `json:"notes"`
}

// AddressResponse represents an address without sensitive data.
type AddressResponse struct {
	ID           string    `json:"id"`
	Label        string    `json:"label"`
	AddressLine1 string    `json:"address_line1"`
	AddressLine2 string    `json:"address_line2"`
	City         string    `json:"city"`
	State        string    `json:"state"`
	PostalCode   string    `json:"postal_code"`
	Country      string    `json:"country"`
	Lat          float64   `json:"lat"`
	Lng          float64   `json:"lng"`
	IsDefault    bool      `json:"is_default"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// CreateAddressRequest body for adding a new address.
type CreateAddressRequest struct {
	Label        string  `json:"label" binding:"required,oneof=home office other"`
	AddressLine1 string  `json:"address_line1" binding:"required"`
	AddressLine2 string  `json:"address_line2"`
	City         string  `json:"city" binding:"required"`
	State        string  `json:"state" binding:"required"`
	PostalCode   string  `json:"postal_code" binding:"required"`
	Country      string  `json:"country"`
	Lat          float64 `json:"lat" binding:"required"`
	Lng          float64 `json:"lng" binding:"required"`
	IsDefault    bool    `json:"is_default"`
}

// UpdateAddressRequest for partial address updates using pointers.
type UpdateAddressRequest struct {
	Label        *string  `json:"label" binding:"omitempty,oneof=home office other"`
	AddressLine1 *string  `json:"address_line1"`
	AddressLine2 *string  `json:"address_line2"`
	City         *string  `json:"city"`
	State        *string  `json:"state"`
	PostalCode   *string  `json:"postal_code"`
	Country      *string  `json:"country"`
	Lat          *float64 `json:"lat"`
	Lng          *float64 `json:"lng"`
	IsDefault    *bool    `json:"is_default"`
}

// PaymentMethodResponse masks the provider_token field for security.
// provider_token is never exposed in responses; only provider, brand, last4, and is_default are safe for clients.
type PaymentMethodResponse struct {
	ID        string    `json:"id"`
	Provider  string    `json:"provider"`
	Brand     *string   `json:"brand"`
	Last4     *string   `json:"last4"`
	IsDefault bool      `json:"is_default"`
	CreatedAt time.Time `json:"created_at"`
}

// CardSetupSessionResponse carries the URL to redirect the client to in
// order to securely add a new card via hosted Checkout (mode=setup, no
// charge). No card data ever touches this backend.
type CardSetupSessionResponse struct {
	CheckoutURL string `json:"checkout_url"`
}

// CreatePaymentMethodRequest body for adding a new payment method.
type CreatePaymentMethodRequest struct {
	Provider      string `json:"provider" binding:"required,oneof=flutterwave paystack card"`
	ProviderToken string `json:"provider_token" binding:"required"`
	IsDefault     bool   `json:"is_default"`
}
