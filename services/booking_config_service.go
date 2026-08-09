package services

import (
	"errors"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
)

// GetBookingConfig returns the client-facing subset of platform settings
// the booking-creation screen needs to build its own rules — which dates
// are selectable, whether recurring is offered at all, whether/how much
// the express surcharge costs — entirely from admin-configured values,
// never hardcoded on the frontend.
func GetBookingConfig() (*dto.BookingConfigResponse, error) {
	settings, err := GetPlatformSettings()
	if err != nil {
		return nil, err
	}

	return &dto.BookingConfigResponse{
		ExpiryTimeMinutes:         settings.ExpiryTimeMinutes,
		MaxAdvanceDays:            settings.MaxAdvanceDays,
		MinLeadTimeHours:          settings.MinLeadTimeHours,
		AllowRecurring:            settings.AllowRecurring,
		AllowSameDay:              settings.AllowSameDay,
		ExpressJobSurcharge:       settings.ExpressJobSurcharge,
		ExpressJobSurchargeAmount: parseSettingsAmount(settings.ExpressJobSurchargeAmount),
		EarlyCancellationWindowH:  settings.EarlyCancellationWindowHours,
		EarlyCancellationFee:      parseSettingsAmount(settings.EarlyCancellationFeeAmount),
		FreeCancellationWindowH:   settings.FreeCancellationWindowHours,
		WaiveFirstCancellation:    settings.WaiveFirstCancellation,
		Currency:                  settings.Currency,
	}, nil
}

// GetCancellationPreview tells the client exactly what will happen if they
// cancel THIS booking right now — reusing EvaluateCancellation (the exact
// same function the actual cancel endpoint calls) so the number shown in a
// confirmation popup can never drift from what's actually charged when they
// confirm.
func GetCancellationPreview(clientID, bookingID uuid.UUID) (*dto.CancellationPreviewResponse, error) {
	var booking models.Booking
	if err := database.DB.First(&booking, "id = ? AND client_id = ?", bookingID, clientID).Error; err != nil {
		return nil, errors.New("booking not found")
	}

	settings, err := GetPlatformSettings()
	if err != nil {
		return nil, err
	}

	isFirst := isFirstCancellationForClient(booking.ClientID, booking.ID)

	canCancel, _, _, feeDeducted, _, err := EvaluateCancellation(&booking)
	if err != nil {
		return nil, err
	}

	return &dto.CancellationPreviewResponse{
		WaiveFirstCancellation:   settings.WaiveFirstCancellation,
		IsFirstCancellation:      isFirst,
		EarlyCancellationWindowH: settings.EarlyCancellationWindowHours,
		EarlyCancellationFee:     parseSettingsAmount(settings.EarlyCancellationFeeAmount),
		FeeApplies:               canCancel && feeDeducted > 0,
		EstimatedFee:             feeDeducted,
		Currency:                 settings.Currency,
	}, nil
}
