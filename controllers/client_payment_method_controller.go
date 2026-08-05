package controllers

import (
	"net/http"

	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
)

// GetClientPaymentMethods returns all payment methods for the authenticated client (with provider_token masked).
func GetClientPaymentMethods(c *gin.Context) {
	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	methods, err := services.GetClientPaymentMethods(userID)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "payment methods fetched", methods)
}

// CreatePaymentMethod creates a new payment method for the authenticated client.
//
// Deprecated for card payments: this trusts a client-supplied provider_token
// with no verification against the provider. It's kept for other providers
// (flutterwave/paystack tokens already verified client-side) but the mobile
// app's "Add New Card" flow should use CreateCardSetupSession below instead,
// which never trusts anything the client sends — the card is saved only
// after Stripe itself confirms it via webhook.
func CreatePaymentMethod(c *gin.Context) {
	var req dto.CreatePaymentMethodRequest
	if !bindJSON(c, &req) {
		return
	}

	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	method, err := services.CreatePaymentMethod(userID, req)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusCreated, "payment method created", method)
}

// DeletePaymentMethod deletes a payment method for the authenticated client.
func DeletePaymentMethod(c *gin.Context) {
	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	methodID := c.Param("id")
	err = services.DeletePaymentMethod(userID, methodID)
	if err != nil {
		if err.Error() == "payment method not found" {
			utils.NotFound(c, err.Error())
			return
		}
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "payment method deleted", nil)
}

// SetPaymentMethodDefault sets a specific payment method as the default.
func SetPaymentMethodDefault(c *gin.Context) {
	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	methodID := c.Param("id")
	method, err := services.SetPaymentMethodDefault(userID, methodID)
	if err != nil {
		if err.Error() == "payment method not found" {
			utils.NotFound(c, err.Error())
			return
		}
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "payment method set as default", method)
}

// CreateCardSetupSession starts a hosted, secure Stripe Checkout session
// (mode=setup) so the client can add a new card without it ever touching
// this backend. Returns a checkout_url the app should open; the card is
// only actually saved once Stripe's webhook confirms completion.
func CreateCardSetupSession(c *gin.Context) {
	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	session, err := services.InitiateCardSetup(userID)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "card setup session created", session)
}
