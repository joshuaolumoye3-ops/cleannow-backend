package admin

import (
	"net/http"

	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
)

func ListAdminCleaners(c *gin.Context) {
	query := dto.AdminCleanerListQuery{}
	if err := c.ShouldBindQuery(&query); err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	result, err := services.GetAdminCleaners(c, query)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "cleaners fetched", result)
}

func GetAdminCleaner(c *gin.Context) {
	result, err := services.GetAdminCleanerDetail(c, c.Param("id"))
	if err != nil {
		utils.NotFound(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "cleaner details fetched", result)
}

func GetAdminCleanerDocuments(c *gin.Context) {
	result, err := services.GetAdminCleanerDocuments(c, c.Param("id"))
	if err != nil {
		utils.NotFound(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "cleaner documents fetched", result)
}

func ApproveAdminCleaner(c *gin.Context) {
	result, err := services.ApproveCleaner(c, c.Param("id"))
	if err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "cleaner approved", result)
}

func RejectAdminCleaner(c *gin.Context) {
	var body dto.AdminRejectCleanerRequest
	if !controllers.BindJSON(c, &body) {
		return
	}

	result, err := services.RejectCleaner(c, c.Param("id"), body.Reason)
	if err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "cleaner rejected", result)
}

func SuspendAdminCleaner(c *gin.Context) {
	var body dto.AdminSuspendCleanerRequest
	if !controllers.BindJSON(c, &body) {
		return
	}

	result, err := services.SuspendCleaner(c, c.Param("id"), body.Reason)
	if err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "cleaner suspended", result)
}

func UnsuspendAdminCleaner(c *gin.Context) {
	result, err := services.UnsuspendCleaner(c, c.Param("id"))
	if err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "cleaner unsuspended", result)
}

func AdjustAdminCleanerCommission(c *gin.Context) {
	var body dto.AdminAdjustCommissionRequest
	if !controllers.BindJSON(c, &body) {
		return
	}

	result, err := services.AdjustCleanerCommission(c, c.Param("id"), body.Rate, body.TierName)
	if err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "commission updated", result)
}

func ReassignAdminCleanerJobs(c *gin.Context) {
	result, err := services.ReassignCleanerJobs(c, c.Param("id"))
	if err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "cleaner jobs reassigned", result)
}

func DeleteAdminCleaner(c *gin.Context) {
	result, err := services.DeleteCleaner(c, c.Param("id"))
	if err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "cleaner deleted", result)
}
