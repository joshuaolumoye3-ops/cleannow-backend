package admin

import (
	"net/http"
	"strings"

	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
)

type adminReportExportRequest struct {
	ReportType string                 `json:"report_type" binding:"required,oneof=bookings customers cleaners transactions revenue"`
	Format     string                 `json:"format" binding:"required,oneof=csv pdf"`
	Filters    map[string]interface{} `json:"filters"`
}

func ExportAdminReport(c *gin.Context) {
	var req adminReportExportRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	data, filename, err := services.ExportAdminReport(req.ReportType, req.Filters, req.Format)
	if err != nil {
		if req.Format == "pdf" || strings.Contains(err.Error(), "pdf export is not implemented") {
			c.JSON(http.StatusNotImplemented, utils.APIResponse{Success: false, Message: "pdf export not implemented", Error: err.Error()})
			return
		}
		if strings.Contains(err.Error(), "export exceeds max") {
			utils.Fail(c, http.StatusUnprocessableEntity, err.Error(), nil)
			return
		}
		utils.InternalError(c, err.Error())
		return
	}

	c.Header("Content-Disposition", "attachment; filename=\""+filename+"\"")
	c.Data(http.StatusOK, "text/csv", data)
}
