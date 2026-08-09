package controllers

import (
	"net/http"

	"github.com/cleaners/cleannow-backend/dto"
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

// UpsertCleanerBankAccount saves (or edits) the cleaner's payout account.
// Validates the account details in real time — a rejected/invalid account
// returns a clear error and nothing is saved; a valid one is confirmed and
// stored immediately.
func UpsertCleanerBankAccount(c *gin.Context) {
	cleanerID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}

	var req dto.UpsertBankAccountRequest
	if !bindJSON(c, &req) {
		return
	}

	result, err := services.UpsertCleanerBankAccount(cleanerID, req, c.ClientIP())
	if err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}
	utils.Success(c, http.StatusOK, "payout account saved", result)
}

// GetCleanerPayoutAccountStatus reports whether the cleaner's saved payout
// account is fully verified and able to receive money — re-checked live
// against the payment provider on every call, never a stale cached value.
func GetCleanerPayoutAccountStatus(c *gin.Context) {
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
	utils.Success(c, http.StatusOK, "payout account status retrieved", status)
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
