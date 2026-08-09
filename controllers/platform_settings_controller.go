package controllers

import (
	"net/http"

	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
)

// GetClientBookingSettings returns the non-sensitive settings needed by the
// client booking flow. Admin-only and infrastructure settings stay private.
func GetClientBookingSettings(c *gin.Context) {
	settings, err := services.GetPlatformSettings()
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "booking settings retrieved", gin.H{
		"expiry_time_minutes":          settings.ExpiryTimeMinutes,
		"max_advance_days":             settings.MaxAdvanceDays,
		"min_lead_time_hours":          settings.MinLeadTimeHours,
		"allow_same_day":               settings.AllowSameDay,
		"express_job_surcharge":        settings.ExpressJobSurcharge,
		"express_job_surcharge_amount": settings.ExpressJobSurchargeAmount,
	})
}
