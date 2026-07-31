package controllers

import (
	"net/http"

	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ListServices returns all active services with extras count.
func ListServices(c *gin.Context) {
	servicesList, err := services.ListActiveServices()
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "services fetched", servicesList)
}

// ListServiceExtras returns active extras for a given service.
func ListServiceExtras(c *gin.Context) {
	serviceIDParam := c.Param("id")
	serviceID, err := uuid.Parse(serviceIDParam)
	if err != nil {
		utils.BadRequest(c, "invalid service id", map[string]string{"id": "must be a valid UUID"})
		return
	}

	extras, err := services.ListActiveExtrasForService(serviceID)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "service extras fetched", extras)
}
