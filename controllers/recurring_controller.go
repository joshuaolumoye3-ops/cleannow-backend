package controllers

import (
	"net/http"
	"time"

	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type editRecurringScheduleRequest struct {
	DayOfWeek     *int   `json:"day_of_week" binding:"omitempty,min=0,max=6"`
	PreferredTime string `json:"preferred_time" binding:"omitempty,len=5"`
	Frequency     string `json:"frequency" binding:"omitempty,oneof=weekly biweekly monthly"`
}

// UpdateRecurringAutoFund toggles automatic charging for a series, or
// changes its lead time.
func UpdateRecurringAutoFund(c *gin.Context) {
	seriesID, err := uuid.Parse(c.Param("series_id"))
	if err != nil {
		utils.BadRequest(c, "invalid series_id", nil)
		return
	}
	clientID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Fail(c, http.StatusUnauthorized, "unauthorized", nil)
		return
	}

	var req struct {
		Enabled   bool `json:"enabled"`
		LeadHours int  `json:"lead_hours" binding:"omitempty,oneof=2 24"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, "invalid request body", nil)
		return
	}

	if err := services.UpdateRecurringAutoFund(seriesID, clientID, req.Enabled, req.LeadHours); err != nil {
		utils.Fail(c, http.StatusBadRequest, err.Error(), nil)
		return
	}
	utils.Success(c, http.StatusOK, "auto-fund settings updated", map[string]interface{}{
		"auto_fund_enabled":    req.Enabled,
		"auto_fund_lead_hours": req.LeadHours,
	})
}

func GetRecurringSeries(c *gin.Context) {
	seriesID := c.Param("series_id")
	if _, err := uuid.Parse(seriesID); err != nil {
		utils.BadRequest(c, "invalid series_id", nil)
		return
	}

	clientID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Fail(c, http.StatusUnauthorized, "unauthorized", nil)
		return
	}

	out, err := services.GetRecurringSeries(seriesID, clientID.String())
	if err != nil {
		utils.NotFound(c, "recurring series not found")
		return
	}

	utils.Success(c, http.StatusOK, "recurring series retrieved", out)
}

// OpenNextRecurringOccurrence lets the client open (and pay for) the next
// occurrence of a weekly/monthly series once the current one is complete.
func OpenNextRecurringOccurrence(c *gin.Context) {
	seriesIDStr := c.Param("series_id")
	seriesID, err := uuid.Parse(seriesIDStr)
	if err != nil {
		utils.BadRequest(c, "invalid series_id", nil)
		return
	}

	clientID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Fail(c, http.StatusUnauthorized, "unauthorized", nil)
		return
	}

	resp, err := services.OpenNextRecurringOccurrence(clientID, seriesID)
	if err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "next occurrence opened", resp)
}

func PauseRecurringSeries(c *gin.Context) {
	seriesID := c.Param("series_id")
	if _, err := uuid.Parse(seriesID); err != nil {
		utils.BadRequest(c, "invalid series_id", nil)
		return
	}

	clientID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Fail(c, http.StatusUnauthorized, "unauthorized", nil)
		return
	}

	if err := services.PauseSeries(seriesID, clientID.String(), nil); err != nil {
		utils.Fail(c, http.StatusInternalServerError, "failed to pause recurring series", nil)
		return
	}

	utils.Success(c, http.StatusOK, "recurring series paused", map[string]interface{}{"status": "paused"})
}

func ResumeRecurringSeries(c *gin.Context) {
	seriesID := c.Param("series_id")
	if _, err := uuid.Parse(seriesID); err != nil {
		utils.BadRequest(c, "invalid series_id", nil)
		return
	}

	clientID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Fail(c, http.StatusUnauthorized, "unauthorized", nil)
		return
	}

	if err := services.ResumeSeries(seriesID, clientID.String(), nil); err != nil {
		utils.Fail(c, http.StatusInternalServerError, "failed to resume recurring series", nil)
		return
	}

	utils.Success(c, http.StatusOK, "recurring series resumed", map[string]interface{}{"status": "active"})
}

func EditRecurringSchedule(c *gin.Context) {
	seriesID := c.Param("series_id")
	if _, err := uuid.Parse(seriesID); err != nil {
		utils.BadRequest(c, "invalid series_id", nil)
		return
	}

	clientID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Fail(c, http.StatusUnauthorized, "unauthorized", nil)
		return
	}

	var req editRecurringScheduleRequest
	if !bindJSON(c, &req) {
		return
	}

	if req.PreferredTime != "" {
		if _, err := time.Parse("15:04", req.PreferredTime); err != nil {
			utils.BadRequest(c, "preferred_time must use HH:MM format", nil)
			return
		}
	}

	if req.DayOfWeek == nil && req.PreferredTime == "" && req.Frequency == "" {
		utils.BadRequest(c, "at least one field must be provided", nil)
		return
	}

	if err := services.EditSchedule(seriesID, clientID.String(), req.DayOfWeek, req.PreferredTime, req.Frequency, nil); err != nil {
		utils.Fail(c, http.StatusInternalServerError, "failed to edit recurring series schedule", nil)
		return
	}

	utils.Success(c, http.StatusOK, "recurring series schedule updated", nil)
}

func CancelRecurringSeries(c *gin.Context) {
	seriesID := c.Param("series_id")
	if _, err := uuid.Parse(seriesID); err != nil {
		utils.BadRequest(c, "invalid series_id", nil)
		return
	}

	clientID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Fail(c, http.StatusUnauthorized, "unauthorized", nil)
		return
	}

	result, err := services.CancelSeries(seriesID, clientID.String(), nil)
	if err != nil {
		utils.Fail(c, http.StatusInternalServerError, "failed to cancel recurring series", nil)
		return
	}

	utils.Success(c, http.StatusOK, "recurring series cancelled", result)
}
