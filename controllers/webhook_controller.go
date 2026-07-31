package controllers

import (
	"log"
	"net/http"

	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
)

// HandleFlutterwaveWebhook processes incoming Flutterwave webhook events.
func HandleFlutterwaveWebhook(c *gin.Context) {
	if err := services.HandleFlutterwaveWebhook(c); err != nil {
		log.Printf("flutterwave webhook error: %v", err)
		// Return 200 to avoid retries for unhandled event types; log error for investigation.
		utils.Success(c, http.StatusOK, "processed", nil)
		return
	}
	utils.Success(c, http.StatusOK, "processed", nil)
}

// HandlePaystackWebhook processes incoming Paystack webhook events.
func HandlePaystackWebhook(c *gin.Context) {
	if err := services.HandlePaystackWebhook(c); err != nil {
		log.Printf("paystack webhook error: %v", err)
		utils.Success(c, http.StatusOK, "processed", nil)
		return
	}
	utils.Success(c, http.StatusOK, "processed", nil)
}
