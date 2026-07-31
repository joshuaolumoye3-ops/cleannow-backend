package controllers

import (
	"net/http"

	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
)

// GetClientAddresses returns all addresses for the authenticated client.
func GetClientAddresses(c *gin.Context) {
	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	addresses, err := services.GetClientAddresses(userID)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "addresses fetched", addresses)
}

// CreateAddress creates a new address for the authenticated client.
func CreateAddress(c *gin.Context) {
	var req dto.CreateAddressRequest
	if !bindJSON(c, &req) {
		return
	}

	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	address, err := services.CreateAddress(userID, req)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusCreated, "address created", address)
}

// UpdateAddress updates an address for the authenticated client (partial updates allowed).
func UpdateAddress(c *gin.Context) {
	var req dto.UpdateAddressRequest
	if !bindJSON(c, &req) {
		return
	}

	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	addressID := c.Param("id")
	address, err := services.UpdateAddress(userID, addressID, req)
	if err != nil {
		if err.Error() == "address not found" {
			utils.NotFound(c, err.Error())
			return
		}
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "address updated", address)
}

// DeleteAddress deletes an address for the authenticated client.
func DeleteAddress(c *gin.Context) {
	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	addressID := c.Param("id")
	err = services.DeleteAddress(userID, addressID)
	if err != nil {
		if err.Error() == "address not found" {
			utils.NotFound(c, err.Error())
			return
		}
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "address deleted", nil)
}
