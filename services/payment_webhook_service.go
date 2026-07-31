package services

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"log"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Flutterwave webhook payload minimal shape
type flutterwaveEvent struct {
	Event string `json:"event"`
	Data  struct {
		TxRef    string `json:"tx_ref"`
		Status   string `json:"status"`
		Amount   int64  `json:"amount"`
		ChargeID string `json:"id"`
	} `json:"data"`
}

// Paystack webhook payload minimal shape
type paystackEvent struct {
	Event string `json:"event"`
	Data  struct {
		Reference string `json:"reference"`
		Status    string `json:"status"`
		Amount    int64  `json:"amount"`
	} `json:"data"`
}

// HandleFlutterwaveWebhook parses and processes the webhook request body.
func HandleFlutterwaveWebhook(c *gin.Context) error {
	body, err := ioutil.ReadAll(c.Request.Body)
	if err != nil {
		return fmt.Errorf("read body: %w", err)
	}
	var ev flutterwaveEvent
	if err := json.Unmarshal(body, &ev); err != nil {
		return fmt.Errorf("invalid payload: %w", err)
	}

	// Find payment by provider_reference (charge id or tx_ref depending on your integration)
	var payment models.Payment
	if err := database.DB.Where("provider_reference = ? OR provider_reference = ?", ev.Data.ChargeID, ev.Data.TxRef).First(&payment).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			log.Printf("flutterwave webhook: payment not found for ref %s/%s", ev.Data.ChargeID, ev.Data.TxRef)
			return nil
		}
		return err
	}

	switch ev.Data.Status {
	case "successful", "authorized":
		if err := updatePaymentAndTriggerMatching(database.DB, &payment, PaymentStatusHeld); err != nil {
			return err
		}
	default:
		// mark failed
		if err := database.DB.Model(&payment).Update("status", PaymentStatusFailed).Error; err != nil {
			return err
		}
		// move booking to PAYMENT_FAILED
		var booking models.Booking
		if err := database.DB.First(&booking, "id = ?", payment.BookingID).Error; err == nil {
			_ = TransitionBookingStatus(database.DB, &booking, string(dto.BookingStatusPaymentFailed), "payment failed via flutterwave webhook", "system")
		}
	}
	return nil
}

// HandlePaystackWebhook parses and processes Paystack webhook requests.
func HandlePaystackWebhook(c *gin.Context) error {
	body, err := ioutil.ReadAll(c.Request.Body)
	if err != nil {
		return fmt.Errorf("read body: %w", err)
	}
	var ev paystackEvent
	if err := json.Unmarshal(body, &ev); err != nil {
		return fmt.Errorf("invalid payload: %w", err)
	}
	var payment models.Payment
	if err := database.DB.Where("provider_reference = ?", ev.Data.Reference).First(&payment).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			log.Printf("paystack webhook: payment not found for ref %s", ev.Data.Reference)
			return nil
		}
		return err
	}

	switch ev.Data.Status {
	case "success", "authorized":
		if err := updatePaymentAndTriggerMatching(database.DB, &payment, PaymentStatusHeld); err != nil {
			return err
		}
	default:
		if err := database.DB.Model(&payment).Update("status", PaymentStatusFailed).Error; err != nil {
			return err
		}
		var booking models.Booking
		if err := database.DB.First(&booking, "id = ?", payment.BookingID).Error; err == nil {
			_ = TransitionBookingStatus(database.DB, &booking, string(dto.BookingStatusPaymentFailed), "payment failed via paystack webhook", "system")
		}
	}
	return nil
}

func updatePaymentAndTriggerMatching(db *gorm.DB, payment *models.Payment, newStatus string) error {
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(payment).Updates(map[string]interface{}{"status": newStatus}).Error; err != nil {
			return err
		}
		var booking models.Booking
		if err := tx.First(&booking, "id = ?", payment.BookingID).Error; err != nil {
			return err
		}
		if err := TransitionBookingStatus(tx, &booking, string(dto.BookingStatusPaymentHeld), "payment confirmed via webhook", "system"); err != nil {
			return err
		}
		// Trigger matching (non-blocking): call matching service function synchronously here.
		if _, err := TriggerMatchingEngineByID(booking.ID.String()); err != nil {
			// don't fail the transaction because matching may be best-effort; log instead
			log.Printf("trigger matching error: %v", err)
		}
		return nil
	})
	return err
}
