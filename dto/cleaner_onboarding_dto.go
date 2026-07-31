package dto

// DTOs for cleaner onboarding endpoints.

type CleanerContactAddressRequest struct {
	AddressLine1 string  `json:"address_line1" binding:"required"`
	AddressLine2 string  `json:"address_line2"`
	City         string  `json:"city" binding:"required"`
	State        string  `json:"state" binding:"required"`
	PostalCode   string  `json:"postal_code" binding:"required"`
	Lat          float64 `json:"lat" binding:"required"`
	Lng          float64 `json:"lng" binding:"required"`
}

type CleanerServicesRequest struct {
	ServiceIDs   []string `json:"service_ids" binding:"required,dive,uuid4"`
	WorkRadiusKM float64  `json:"work_radius_km" binding:"required,gt=0"`
}

type AvailabilitySlot struct {
	DayOfWeek int    `json:"day_of_week" binding:"required,min=0,max=6"`
	StartTime string `json:"start_time" binding:"required"`
	EndTime   string `json:"end_time" binding:"required"`
}

type CleanerAvailabilityRequest struct {
	Slots []AvailabilitySlot `json:"slots" binding:"required,dive"`
}

type CleanerBankDetailsRequest struct {
	BankName      string  `json:"bank_name" binding:"required"`
	AccountName   string  `json:"account_name" binding:"required"`
	AccountNumber string  `json:"account_number" binding:"required"`
	BankCode      *string `json:"bank_code"`
}

// ValidCleanerDocumentTypes is the canonical list of document types the
// cleaner onboarding flow accepts. Used by both the controller (to validate
// incoming uploads) and the frontend contract (kept in sync manually).
var ValidCleanerDocumentTypes = map[string]bool{
	"national_id":      true,
	"proof_of_address": true,
	"insurance":        true,
	"background_check": true,
}

// MaxDocumentUploadSizeMB is the hard cap enforced server-side for a single
// document upload. Keep this in sync with the frontend's own pre-check in
// documents.tsx so users get a fast, friendly error instead of waiting on
// a round trip that will fail anyway.
const MaxDocumentUploadSizeMB = 10
