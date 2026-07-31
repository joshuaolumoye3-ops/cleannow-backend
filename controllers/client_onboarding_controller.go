package controllers

import (
	"net/http"

	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
)

func AddAddressOnboarding(c *gin.Context) {
	var req dto.AddressOnboardingRequest
	if !bindJSON(c, &req) {
		return
	}

	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	address, err := services.AddOnboardingAddress(userID, req)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusCreated, "address saved", address)
}

func AddPropertyTypeOnboarding(c *gin.Context) {
	var req dto.PropertyTypeOnboardingRequest
	if !bindJSON(c, &req) {
		return
	}

	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	profile, err := services.AddOnboardingPropertyType(userID, req)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "property type saved", profile)
}

func AddPaymentMethodOnboarding(c *gin.Context) {
	var req dto.PaymentMethodOnboardingRequest
	if !bindJSON(c, &req) {
		return
	}

	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	paymentMethod, err := services.AddOnboardingPaymentMethod(userID, req)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusCreated, "payment method saved", paymentMethod)
}

func GetOnboardingStatus(c *gin.Context) {
	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	status, err := services.GetOnboardingStatus(userID)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "onboarding status fetched", status)
}

// Note: bindJSON and getUserIDFromContext are defined in controllers/helpers.go
