package dto

// Client onboarding DTOs for request validation and status response.
type AddressOnboardingRequest struct {
	Label        string  `json:"label" binding:"required,oneof=home office other"`
	AddressLine1 string  `json:"address_line1" binding:"required"`
	AddressLine2 string  `json:"address_line2"`
	City         string  `json:"city" binding:"required"`
	State        string  `json:"state" binding:"required"`
	PostalCode   string  `json:"postal_code" binding:"required"`
	Country      string  `json:"country"`
	Lat          float64 `json:"lat"`
	Lng          float64 `json:"lng"`
	IsDefault    bool    `json:"is_default"`
}

type PropertyTypeOnboardingRequest struct {
	PropertyType string   `json:"property_type" binding:"required,oneof=apartment house office other"`
	Bedrooms     int      `json:"bedrooms" binding:"required,min=0"`
	Bathrooms    int      `json:"bathrooms" binding:"required,min=0"`
	SizeSQM      *float64 `json:"size_sqm"`
	Notes        *string  `json:"notes"`
}

type PaymentMethodOnboardingRequest struct {
	Provider      string `json:"provider" binding:"required,oneof=flutterwave paystack card"`
	ProviderToken string `json:"provider_token" binding:"required"`
	IsDefault     bool   `json:"is_default"`
}

type OnboardingStatusResponse struct {
	AddressAdded       bool `json:"address_added"`
	PropertyTypeAdded  bool `json:"property_type_added"`
	PaymentMethodAdded bool `json:"payment_method_added"`
	OnboardingComplete bool `json:"onboarding_complete"`
}

type ClientProfileResponse struct {
	PropertyType string   `json:"property_type"`
	Bedrooms     int      `json:"bedrooms"`
	Bathrooms    int      `json:"bathrooms"`
	SizeSQM      *float64 `json:"size_sqm"`
	Notes        *string  `json:"notes"`
	ProfileSet   bool     `json:"profile_set"`
}
