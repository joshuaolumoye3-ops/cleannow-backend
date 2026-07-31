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
