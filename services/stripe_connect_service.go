package services

import (
	"errors"
	"time"

	"github.com/cleaners/cleannow-backend/config"
	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// StartCleanerStripeOnboarding gets (or creates, on first call) the
// cleaner's Stripe Connect Express account and returns a fresh hosted
// onboarding URL for them to open. Safe to call repeatedly — subsequent
// calls reuse the existing account id and just issue a new Account Link
// (Stripe's links expire after a few minutes).
func StartCleanerStripeOnboarding(cleanerID uuid.UUID, email string) (string, error) {
	var bank models.BankDetail
	err := database.DB.Where("cleaner_id = ?", cleanerID).First(&bank).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return "", err
	}

	accountID := ""
	if bank.StripeAccountID != nil {
		accountID = *bank.StripeAccountID
	}

	if accountID == "" {
		newAccountID, createErr := CreateStripeConnectedAccount(email, "DE")
		if createErr != nil {
			return "", createErr
		}
		accountID = newAccountID

		if bank.ID == uuid.Nil {
			// No BankDetail row yet at all (cleaner hasn't filled in
			// onboarding bank details) — create a placeholder row just to
			// hold the Stripe account id; the rest of the onboarding form
			// fields get filled in normally via the existing
			// /cleaner/onboarding/bank-details endpoint. Stripe itself
			// collects the actual bank account as part of the hosted
			// onboarding flow, so BankName/AccountNumber here can stay
			// blank until the cleaner also submits that form.
			bank = models.BankDetail{
				CleanerID:       cleanerID,
				BankName:        "",
				AccountName:     "",
				AccountNumber:   "",
				StripeAccountID: &accountID,
			}
			if err := database.DB.Create(&bank).Error; err != nil {
				return "", err
			}
		} else {
			if err := database.DB.Model(&bank).Update("stripe_account_id", accountID).Error; err != nil {
				return "", err
			}
		}
	}

	refreshURL := config.App.AppBaseURL + "/api/v1/cleaner/payouts/stripe/onboard"
	returnURL := config.App.AppBaseURL + "/api/v1/cleaner/payouts/stripe/status"
	link, err := CreateStripeAccountOnboardingLink(accountID, refreshURL, returnURL)
	if err != nil {
		return "", err
	}
	return link, nil
}

// GetCleanerStripeStatus re-verifies the cleaner's connected account
// directly with Stripe (never trusts a stale cached flag) and persists the
// result so processPayoutTransfer's fast-path check stays accurate.
func GetCleanerStripeStatus(cleanerID uuid.UUID) (map[string]interface{}, error) {
	var bank models.BankDetail
	if err := database.DB.Where("cleaner_id = ?", cleanerID).First(&bank).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) || bank.StripeAccountID == nil {
			return map[string]interface{}{"connected": false, "payouts_enabled": false}, nil
		}
		return nil, err
	}
	if bank.StripeAccountID == nil || *bank.StripeAccountID == "" {
		return map[string]interface{}{"connected": false, "payouts_enabled": false}, nil
	}

	payoutsEnabled, detailsSubmitted, err := GetStripeConnectedAccountStatus(*bank.StripeAccountID)
	if err != nil {
		return nil, err
	}

	updates := map[string]interface{}{"stripe_payouts_enabled": payoutsEnabled}
	if payoutsEnabled && bank.StripeOnboardedAt == nil {
		now := time.Now()
		updates["stripe_onboarded_at"] = &now
	}
	if err := database.DB.Model(&bank).Updates(updates).Error; err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"connected":         true,
		"payouts_enabled":   payoutsEnabled,
		"details_submitted": detailsSubmitted,
	}, nil
}
