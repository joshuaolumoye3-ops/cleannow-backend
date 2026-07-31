package services

import (
	"fmt"
	"log"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	OnboardingStepAddressDone      = 1
	OnboardingStepPropertyTypeDone = 2
	OnboardingStepPaymentDone      = 3
)

func AddOnboardingAddress(userID uuid.UUID, req dto.AddressOnboardingRequest) (*models.Address, error) {
	country := req.Country
	if country == "" {
		country = "DE" // Default to Germany if not provided
	}

	address := &models.Address{
		UserID:       userID,
		Label:        req.Label,
		AddressLine1: req.AddressLine1,
		AddressLine2: req.AddressLine2,
		City:         req.City,
		State:        req.State,
		PostalCode:   req.PostalCode,
		Country:      country,
		Lat:          req.Lat,
		Lng:          req.Lng,
		IsDefault:    req.IsDefault,
	}

	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if req.IsDefault {
			if err := tx.Model(&models.Address{}).
				Where("user_id = ?", userID).
				Update("is_default", false).Error; err != nil {
				return err
			}
		}

		if err := tx.Create(address).Error; err != nil {
			return err
		}

		return updateProfileStep(tx, userID, OnboardingStepAddressDone)
	})

	if err != nil {
		return nil, fmt.Errorf("creating address: %w", err)
	}

	return address, nil
}

func AddOnboardingPropertyType(userID uuid.UUID, req dto.PropertyTypeOnboardingRequest) (*models.ClientProfile, error) {
	profile, err := upsertClientProfile(userID)
	if err != nil {
		return nil, err
	}

	profile.PropertyType = req.PropertyType
	profile.Bedrooms = req.Bedrooms
	profile.Bathrooms = req.Bathrooms
	profile.SizeSQM = req.SizeSQM
	profile.Notes = req.Notes

	if err := database.DB.Save(profile).Error; err != nil {
		return nil, fmt.Errorf("saving client profile: %w", err)
	}

	if err := updateProfileStep(database.DB, userID, OnboardingStepPropertyTypeDone); err != nil {
		return nil, err
	}

	return profile, nil
}

func AddOnboardingPaymentMethod(userID uuid.UUID, req dto.PaymentMethodOnboardingRequest) (*models.PaymentMethod, error) {
	paymentMethod := &models.PaymentMethod{
		UserID:        userID,
		Provider:      req.Provider,
		ProviderToken: req.ProviderToken,
		IsDefault:     req.IsDefault,
	}

	// TODO: verify token with payment provider API, ensure token is valid.
	log.Printf("[onboarding] received payment token for user=%s provider=%s", userID, req.Provider)

	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if req.IsDefault {
			if err := tx.Model(&models.PaymentMethod{}).
				Where("user_id = ?", userID).
				Update("is_default", false).Error; err != nil {
				return err
			}
		}

		if err := tx.Create(paymentMethod).Error; err != nil {
			return err
		}

		return updateProfileStep(tx, userID, OnboardingStepPaymentDone)
	})

	if err != nil {
		return nil, fmt.Errorf("creating payment method: %w", err)
	}

	return paymentMethod, nil
}

func GetOnboardingStatus(userID uuid.UUID) (*dto.OnboardingStatusResponse, error) {
	var addressCount int64
	var paymentMethodCount int64
	var profile models.ClientProfile

	if err := database.DB.Model(&models.Address{}).
		Where("user_id = ?", userID).
		Count(&addressCount).Error; err != nil {
		return nil, err
	}

	if err := database.DB.Model(&models.PaymentMethod{}).
		Where("user_id = ?", userID).
		Count(&paymentMethodCount).Error; err != nil {
		return nil, err
	}

	err := database.DB.Where("user_id = ?", userID).First(&profile).Error
	profileExists := err == nil

	status := &dto.OnboardingStatusResponse{
		AddressAdded:       addressCount > 0,
		PropertyTypeAdded:  profileExists && profile.PropertyType != "",
		PaymentMethodAdded: paymentMethodCount > 0,
	}
	status.OnboardingComplete = status.AddressAdded && status.PropertyTypeAdded && status.PaymentMethodAdded

	return status, nil
}

func upsertClientProfile(userID uuid.UUID) (*models.ClientProfile, error) {
	var profile models.ClientProfile
	if err := database.DB.Where("user_id = ?", userID).First(&profile).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			profile = models.ClientProfile{UserID: userID}
			if err := database.DB.Create(&profile).Error; err != nil {
				return nil, fmt.Errorf("creating client profile: %w", err)
			}
			return &profile, nil
		}
		return nil, err
	}
	return &profile, nil
}

func updateProfileStep(tx *gorm.DB, userID uuid.UUID, step int) error {
	var profile models.ClientProfile
	if err := tx.Where("user_id = ?", userID).First(&profile).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			profile = models.ClientProfile{UserID: userID, OnboardingStep: step}
			return tx.Create(&profile).Error
		}
		return err
	}

	if profile.OnboardingStep < step {
		profile.OnboardingStep = step
		return tx.Save(&profile).Error
	}

	return nil
}
