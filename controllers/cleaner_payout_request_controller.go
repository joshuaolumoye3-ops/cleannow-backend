package controllers

import (
	"net/http"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
)

// GetPayoutWithdrawalInfo powers the "request a withdrawal" screen: current
// available balance, the admin-configured minimum, the cleaner's saved
// (masked) payout account, and whether a request is already in flight.
func GetPayoutWithdrawalInfo(c *gin.Context) {
	cleanerID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}

	info, err := services.GetPayoutWithdrawalInfo(cleanerID)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}
	utils.Success(c, http.StatusOK, "withdrawal info retrieved", info)
}

// StartCleanerStripeOnboarding creates (if needed) the cleaner's Stripe
// Connect account and returns a fresh hosted onboarding URL. The frontend
// should open this URL (in-app browser / new tab) and let Stripe collect
// KYC + bank account details directly — nothing sensitive passes through
// this backend.
func StartCleanerStripeOnboarding(c *gin.Context) {
	cleanerID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}

	email, _ := c.Get("user_email")
	emailStr, _ := email.(string)
	if emailStr == "" {
		var user models.User
		if err := database.DB.Select("email").First(&user, "id = ?", cleanerID).Error; err == nil {
			emailStr = user.Email
		}
	}

	url, err := services.StartCleanerStripeOnboarding(cleanerID, emailStr)
	if err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}
	utils.Success(c, http.StatusOK, "stripe onboarding link created", gin.H{"onboarding_url": url})
}

// GetCleanerStripeStatus re-checks the cleaner's Stripe Connect account
// status directly with Stripe (payouts_enabled, details_submitted) so the
// app can show "you're all set" vs "finish setting up Stripe" accurately.
func GetCleanerStripeStatus(c *gin.Context) {
	cleanerID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}

	status, err := services.GetCleanerStripeStatus(cleanerID)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}
	utils.Success(c, http.StatusOK, "stripe status retrieved", status)
}
// available balance. It never pays anything out itself — it creates a
// "pending" payout that an admin must review and release before any money
// moves.
func RequestPayout(c *gin.Context) {
	cleanerID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}

	var req dto.RequestPayoutRequest
	if !bindJSON(c, &req) {
		return
	}

	resp, err := services.RequestCleanerPayout(cleanerID, req.AmountMinorUnits)
	if err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}
	utils.Success(c, http.StatusCreated, "withdrawal request submitted", resp)
}
