package services

import (
	"errors"
	"fmt"
	"log"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// GetClientPaymentMethods returns all non-deleted payment methods for a client, with provider_token masked.
func GetClientPaymentMethods(userID uuid.UUID) ([]dto.PaymentMethodResponse, error) {
	var methods []models.PaymentMethod
	if err := database.DB.Where("user_id = ?", userID).Order("created_at DESC").Find(&methods).Error; err != nil {
		return nil, fmt.Errorf("fetching payment methods: %w", err)
	}

	result := make([]dto.PaymentMethodResponse, len(methods))
	for i, m := range methods {
		result[i] = dto.PaymentMethodResponse{
			ID:        m.ID.String(),
			Provider:  m.Provider,
			Brand:     m.Brand,
			Last4:     m.Last4,
			IsDefault: m.IsDefault,
			CreatedAt: m.CreatedAt,
		}
		// provider_token is intentionally excluded (never exposed in response)
	}
	return result, nil
}

// CreatePaymentMethod adds a new payment method for the client.
// If is_default = true, unset is_default on all other methods in a transaction.
// TODO: verify token with payment provider API.
func CreatePaymentMethod(userID uuid.UUID, req dto.CreatePaymentMethodRequest) (*dto.PaymentMethodResponse, error) {
	// TODO: verify token with payment provider API, ensure token is valid.
	log.Printf("[payment] received token for user=%s provider=%s", userID, req.Provider)

	paymentMethod := &models.PaymentMethod{
		UserID:        userID,
		Provider:      req.Provider,
		ProviderToken: req.ProviderToken,
		IsDefault:     req.IsDefault,
	}

	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if req.IsDefault {
			// Unset is_default on all other payment methods
			if err := tx.Model(&models.PaymentMethod{}).
				Where("user_id = ? AND id != ?", userID, paymentMethod.ID).
				Update("is_default", false).Error; err != nil {
				return err
			}
		}

		return tx.Create(paymentMethod).Error
	})

	if err != nil {
		return nil, fmt.Errorf("creating payment method: %w", err)
	}

	return &dto.PaymentMethodResponse{
		ID:        paymentMethod.ID.String(),
		Provider:  paymentMethod.Provider,
		Brand:     paymentMethod.Brand,
		Last4:     paymentMethod.Last4,
		IsDefault: paymentMethod.IsDefault,
		CreatedAt: paymentMethod.CreatedAt,
	}, nil
}

// DeletePaymentMethod soft-deletes a payment method; must belong to the authenticated user.
// If the deleted method was the default and others remain, promote the most-recently-created one.
func DeletePaymentMethod(userID uuid.UUID, methodID string) error {
	methodUUID, err := uuid.Parse(methodID)
	if err != nil {
		return errors.New("invalid payment method id")
	}

	var method models.PaymentMethod
	if err := database.DB.First(&method, "id = ? AND user_id = ?", methodUUID, userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("payment method not found")
		}
		return err
	}

	isDefault := method.IsDefault

	err = database.DB.Transaction(func(tx *gorm.DB) error {
		// Soft delete
		if err := tx.Delete(&method).Error; err != nil {
			return err
		}

		// If deleted method was default, promote the most-recently-created remaining one
		if isDefault {
			var remaining models.PaymentMethod
			if err := tx.Where("user_id = ? AND deleted_at IS NULL", userID).
				Order("created_at DESC").
				First(&remaining).Error; err == nil {
				// A remaining method exists; set it as default
				return tx.Model(&remaining).Update("is_default", true).Error
			}
		}

		return nil
	})

	return err
}

// SetPaymentMethodDefault sets a specific payment method as default for the client.
// Unsets is_default on all others in a transaction.
func SetPaymentMethodDefault(userID uuid.UUID, methodID string) (*dto.PaymentMethodResponse, error) {
	methodUUID, err := uuid.Parse(methodID)
	if err != nil {
		return nil, errors.New("invalid payment method id")
	}

	var method models.PaymentMethod
	if err := database.DB.First(&method, "id = ? AND user_id = ?", methodUUID, userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("payment method not found")
		}
		return nil, err
	}

	err = database.DB.Transaction(func(tx *gorm.DB) error {
		// Unset is_default on all others
		if err := tx.Model(&models.PaymentMethod{}).
			Where("user_id = ? AND id != ?", userID, methodUUID).
			Update("is_default", false).Error; err != nil {
			return err
		}

		// Set this one as default
		return tx.Model(&method).Update("is_default", true).Error
	})

	if err != nil {
		return nil, fmt.Errorf("setting default payment method: %w", err)
	}

	// Refresh from DB
	database.DB.First(&method, methodUUID)

	return &dto.PaymentMethodResponse{
		ID:        method.ID.String(),
		Provider:  method.Provider,
		Brand:     method.Brand,
		Last4:     method.Last4,
		IsDefault: method.IsDefault,
		CreatedAt: method.CreatedAt,
	}, nil
}
