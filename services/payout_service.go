package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type payoutBankDetailSnapshot struct {
	BankName      string  `json:"bank_name"`
	AccountName   string  `json:"account_name"`
	AccountNumber string  `json:"account_number"`
	BankCode      *string `json:"bank_code,omitempty"`
}

// SnapshotBankDetail returns a JSON snapshot of the cleaner's current bank details.
// This is taken at payout creation time and stored permanently so future bank detail
// changes do not alter historical payout records.
func SnapshotBankDetail(cleanerID string, db *gorm.DB) (string, error) {
	if db == nil {
		db = database.DB
	}

	cID, err := uuid.Parse(cleanerID)
	if err != nil {
		return "", err
	}

	var bank models.BankDetail
	if err := db.Where("cleaner_id = ?", cID).First(&bank).Error; err != nil {
		return "", err
	}

	snapshot := payoutBankDetailSnapshot{
		BankName:      bank.BankName,
		AccountName:   bank.AccountName,
		AccountNumber: bank.AccountNumber,
		BankCode:      bank.BankCode,
	}
	payload, err := json.Marshal(snapshot)
	if err != nil {
		return "", fmt.Errorf("marshal bank snapshot: %w", err)
	}
	return string(payload), nil
}
func ParseBankDetailSnapshot(payload string) (*payoutBankDetailSnapshot, error) {
	if payload == "" {
		return nil, errors.New("empty bank detail snapshot")
	}

	var snapshot payoutBankDetailSnapshot
	if err := json.Unmarshal([]byte(payload), &snapshot); err != nil {
		return nil, err
	}
	return &snapshot, nil
}
func appendBookingID(existing string, bookingID string) (string, error) {
	if existing == "" {
		payload, err := json.Marshal([]string{bookingID})
		return string(payload), err
	}

	var ids []string
	if err := json.Unmarshal([]byte(existing), &ids); err != nil {
		return "", err
	}
	for _, id := range ids {
		if id == bookingID {
			return existing, nil
		}
	}
	ids = append(ids, bookingID)
	payload, err := json.Marshal(ids)
	return string(payload), err
}

func ReleasePaymentToPayout(paymentID string, adminID string) (map[string]interface{}, error) {
	pid, err := uuid.Parse(paymentID)
	if err != nil {
		return nil, errors.New("invalid payment id")
	}

	tx := database.DB.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()
	if tx.Error != nil {
		return nil, tx.Error
	}

	var payment models.Payment
	if err := tx.First(&payment, "id = ?", pid).Error; err != nil {
		tx.Rollback()
		return nil, err
	}

	if payment.Status != "captured" {
		tx.Rollback()
		return nil, errors.New("only captured payments can be released for payout")
	}
	if payment.HeldForPayout {
		tx.Rollback()
		return nil, errors.New("payment is on hold for payout and must be addressed before release")
	}
	if payment.PayoutID != nil {
		tx.Rollback()
		return nil, errors.New("payment already bundled into a payout")
	}

	var booking models.Booking
	if err := tx.First(&booking, "id = ?", payment.BookingID).Error; err != nil {
		tx.Rollback()
		return nil, err
	}
	if booking.CleanerID == nil {
		tx.Rollback()
		return nil, errors.New("cannot release payout for a booking without an assigned cleaner")
	}

	gross := payment.Amount
	rate := GetCommissionRate(booking.CleanerID.String(), tx)
	commission := int64(float64(gross) * rate)
	net := gross - commission

	settings, err := FetchOrCreatePlatformSettings(tx)
	if err != nil {
		tx.Rollback()
		return nil, err
	}
	days := settings.PayoutAggregationWindowDays
	if days <= 0 {
		days = 7
	}
	windowStart := time.Now().AddDate(0, 0, -days)
	var payout models.Payout
	if err := tx.Where("cleaner_id = ? AND status = ? AND period_start >= ?", *booking.CleanerID, "pending", windowStart).First(&payout).Error; err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			tx.Rollback()
			return nil, err
		}
		bankSnapshot, err := SnapshotBankDetail(booking.CleanerID.String(), tx)
		if err != nil {
			tx.Rollback()
			return nil, err
		}
		payout = models.Payout{
			CleanerID:          *booking.CleanerID,
			Amount:             gross,
			NetAmount:          net,
			FeeDeducted:        0,
			Status:             "pending",
			Provider:           "bank",
			BankDetailSnapshot: bankSnapshot,
			BookingIDs:         fmt.Sprintf("[\"%s\"]", booking.ID.String()),
			PeriodStart:        time.Now(),
			PeriodEnd:          time.Now(),
		}
		if err := tx.Create(&payout).Error; err != nil {
			tx.Rollback()
			return nil, err
		}
	} else {
		bookingIDs, err := appendBookingID(payout.BookingIDs, booking.ID.String())
		if err != nil {
			tx.Rollback()
			return nil, err
		}
		payout.BookingIDs = bookingIDs
		payout.Amount += gross
		payout.NetAmount += net
		if err := tx.Save(&payout).Error; err != nil {
			tx.Rollback()
			return nil, err
		}
	}

	payment.PayoutID = &payout.ID
	if err := tx.Save(&payment).Error; err != nil {
		tx.Rollback()
		return nil, err
	}

	if err := tx.Commit().Error; err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"payout_id":  payout.ID,
		"amount":     payout.Amount,
		"net_amount": payout.NetAmount,
		"status":     payout.Status,
	}, nil
}

func HoldPaymentForPayout(paymentID, reason, adminID string) error {
	pid, err := uuid.Parse(paymentID)
	if err != nil {
		return errors.New("invalid payment id")
	}

	tx := database.DB.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()
	if tx.Error != nil {
		return tx.Error
	}

	var payment models.Payment
	if err := tx.First(&payment, "id = ?", pid).Error; err != nil {
		tx.Rollback()
		return err
	}
	if payment.Status != "captured" {
		tx.Rollback()
		return errors.New("only captured payments can be held for payout")
	}
	if payment.PayoutID != nil {
		tx.Rollback()
		return errors.New("cannot hold payment already bundled into a payout")
	}
	if payment.HeldForPayout {
		tx.Rollback()
		return errors.New("payment is already held for payout")
	}

	payment.HeldForPayout = true
	payment.PayoutHoldReason = &reason
	if err := tx.Save(&payment).Error; err != nil {
		tx.Rollback()
		return err
	}

	var booking models.Booking
	if err := tx.First(&booking, "id = ?", payment.BookingID).Error; err == nil {
		if err := createAdminBookingStatusLog(tx, &booking, booking.Status, reason); err != nil {
			tx.Rollback()
			return err
		}
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	return nil
}
