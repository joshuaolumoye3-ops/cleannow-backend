package services

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// splitFullName is a best-effort split of a "First Last" style name into
// the first_name/last_name fields Stripe's individual KYC object wants.
// Anything after the first space is treated as the last name (handles
// multi-word surnames reasonably; there is no fully correct general
// solution for name splitting, and Stripe only uses this for KYC display,
// not for matching against the bank account itself).
func splitFullName(fullName string) (first, last string) {
	trimmed := strings.TrimSpace(fullName)
	if trimmed == "" {
		return "", ""
	}
	parts := strings.SplitN(trimmed, " ", 2)
	if len(parts) == 1 {
		return parts[0], ""
	}
	return parts[0], parts[1]
}

// UpsertCleanerBankAccount is the entire "add or edit my payout account"
// flow, and it is intentionally the ONLY place that ever mentions Stripe —
// everywhere else, this is just "your payout account". What happens:
//
//  1. Get-or-create a Stripe Connect account behind the scenes (a "custom"
//     account, which never redirects the cleaner to any Stripe page — this
//     backend submits everything via the API directly).
//  2. Submit the cleaner's name/email/phone as the account's identity
//     info, and record ToS acceptance with the request's IP — required by
//     Stripe before a Custom account can receive payouts, and only
//     possible because the platform (not the cleaner) is driving
//     onboarding end-to-end.
//  3. Attach the bank account they typed in. THIS is the real-time
//     validation step: Stripe checks the IBAN/account-number format and
//     checksum synchronously and returns a clear, specific error the
//     moment something doesn't check out (wrong length, bad check digits,
//     unsupported bank, etc.) — that error is safe to show directly to the
//     cleaner.
//  4. Only once Stripe accepts the account do we save anything locally —
//     so a rejected/invalid account can never overwrite a previously
//     working saved account.
func UpsertCleanerBankAccount(cleanerID uuid.UUID, req dto.UpsertBankAccountRequest, clientIP string) (*dto.BankAccountResult, error) {
	accountHolderName := strings.TrimSpace(req.AccountHolderName)
	accountNumber := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(req.AccountNumber), " ", ""))
	bankName := strings.TrimSpace(req.BankName)
	country := strings.ToUpper(strings.TrimSpace(req.Country))
	if country == "" {
		country = "DE"
	}
	if accountHolderName == "" || accountNumber == "" || bankName == "" {
		return nil, errors.New("account holder name, account number and bank name are all required")
	}

	var user models.User
	if err := database.DB.Select("email", "phone").First(&user, "id = ?", cleanerID).Error; err != nil {
		return nil, fmt.Errorf("loading cleaner profile: %w", err)
	}

	var bank models.BankDetail
	err := database.DB.Where("cleaner_id = ?", cleanerID).First(&bank).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	isNew := errors.Is(err, gorm.ErrRecordNotFound)

	stripeAccountID := ""
	if !isNew && bank.StripeAccountID != nil {
		stripeAccountID = *bank.StripeAccountID
	}
	if stripeAccountID == "" {
		newID, createErr := CreateStripeCustomAccount(user.Email, country)
		if createErr != nil {
			return nil, fmt.Errorf("could not set up your payout account: %w", createErr)
		}
		stripeAccountID = newID
	}

	firstName, lastName := splitFullName(accountHolderName)
	if err := UpdateStripeAccountIndividual(stripeAccountID, firstName, lastName, user.Email, user.Phone, clientIP); err != nil {
		// Non-fatal: identity fields can be completed/corrected later and
		// don't block us from at least validating + saving the bank
		// account itself. Payouts simply won't flow until Stripe considers
		// the account fully verified (checked live via
		// GetStripeConnectedAccountStatus before every transfer).
	}

	externalAccountID, err := SetStripeExternalBankAccount(stripeAccountID, country, "eur", accountHolderName, accountNumber)
	if err != nil {
		// Surface Stripe's specific validation message (e.g. "the account
		// number is invalid") directly — that's the whole point of doing
		// this synchronously instead of a background job.
		return nil, fmt.Errorf("we couldn't verify that account: %w", err)
	}

	maskedNumber := maskAccountNumber(accountNumber)

	err = database.DB.Transaction(func(tx *gorm.DB) error {
		var current models.BankDetail
		lockErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("cleaner_id = ?", cleanerID).First(&current).Error
		now := time.Now()

		if errors.Is(lockErr, gorm.ErrRecordNotFound) {
			current = models.BankDetail{
				CleanerID:         cleanerID,
				BankName:          bankName,
				AccountName:       accountHolderName,
				AccountNumber:     accountNumber,
				IsVerified:        true,
				StripeAccountID:   &stripeAccountID,
				StripeOnboardedAt: &now,
			}
			return tx.Create(&current).Error
		}
		if lockErr != nil {
			return lockErr
		}

		current.BankName = bankName
		current.AccountName = accountHolderName
		current.AccountNumber = accountNumber
		current.IsVerified = true
		current.StripeAccountID = &stripeAccountID
		if current.StripeOnboardedAt == nil {
			current.StripeOnboardedAt = &now
		}
		return tx.Save(&current).Error
	})
	if err != nil {
		return nil, fmt.Errorf("account was verified but saving it failed, please try again: %w", err)
	}

	_ = externalAccountID

	return &dto.BankAccountResult{
		Verified: true,
		Account: &dto.BankDetailSummary{
			BankName:    bankName,
			AccountName: accountHolderName,
			AccountMask: maskedNumber,
		},
	}, nil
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
