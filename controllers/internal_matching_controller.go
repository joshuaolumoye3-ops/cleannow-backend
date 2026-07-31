package controllers

import (
	"net/http"

	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
)

// InternalTriggerMatching triggers the matching engine for a booking.
func InternalTriggerMatching(c *gin.Context) {
	bookingID := c.Param("booking_id")
	count, err := services.TriggerMatchingEngineByID(bookingID)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}
	utils.Success(c, http.StatusOK, "notified", map[string]interface{}{"notified_count": count})
}

// InternalSweepExpired runs the sweep job to expire notifications and re-trigger matching.
func InternalSweepExpired(c *gin.Context) {
	summary, err := services.SweepExpiredNotifications()
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}
	utils.Success(c, http.StatusOK, "sweep complete", summary)
}
