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

// RequestPayout lets a cleaner ask to withdraw a specific amount from their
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
