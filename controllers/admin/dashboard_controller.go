package admin

import (
	"net/http"
	"strings"
	"time"

	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
)

type adminDashboardChartRequest struct {
	StartDate   string `form:"start_date" binding:"omitempty,datetime=2006-01-02"`
	EndDate     string `form:"end_date" binding:"omitempty,datetime=2006-01-02"`
	Granularity string `form:"granularity" binding:"omitempty,oneof=day"`
}

func GetAdminDashboardStats(c *gin.Context) {
	stats, err := services.GetAdminDashboardStats()
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}
	utils.Success(c, http.StatusOK, "dashboard stats retrieved", stats)
}

func GetAdminDashboardChart(c *gin.Context) {
	var req adminDashboardChartRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		utils.BadRequest(c, "invalid query parameters", utils.ValidationErrors(err))
		return
	}

	granularity := strings.TrimSpace(req.Granularity)
	if granularity == "" {
		granularity = "day"
	}

	today := time.Now()
	endDate := today
	startDate := today.AddDate(0, 0, -29)

	if req.StartDate != "" {
		parsed, err := time.Parse("2006-01-02", req.StartDate)
		if err != nil {
			utils.BadRequest(c, "invalid start_date", nil)
			return
		}
		startDate = parsed
	}

	if req.EndDate != "" {
		parsed, err := time.Parse("2006-01-02", req.EndDate)
		if err != nil {
			utils.BadRequest(c, "invalid end_date", nil)
			return
		}
		endDate = parsed
	}

	if endDate.Before(startDate) {
		utils.BadRequest(c, "end_date must be on or after start_date", nil)
		return
	}

	chart, err := services.GetAdminDashboardChart(startDate, endDate, granularity)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "dashboard chart retrieved", chart)
}
