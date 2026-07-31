package admin

import (
	"net/http"

	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
)

func ListAdminDisputes(c *gin.Context) {
	query := dto.AdminDisputeListQuery{}
	if !controllers.BindJSON(c, &query) {
		return
	}

	result, err := services.GetAdminDisputes(c, query)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "disputes fetched", result)
}

func GetAdminDispute(c *gin.Context) {
	disputeID := c.Param("id")
	result, err := services.GetAdminDisputeByID(c, disputeID)
	if err != nil {
		utils.NotFound(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "dispute retrieved", result)
}

func ResolveAdminDispute(c *gin.Context) {
	var body dto.AdminResolveDisputeRequest
	if !controllers.BindJSON(c, &body) {
		return
	}

	resolvedBy := controllers.GetCurrentUserID(c)
	if resolvedBy == "" {
		utils.Unauthorized(c, "unable to resolve dispute without admin context")
		return
	}

	result, err := services.ResolveDispute(c, c.Param("id"), resolvedBy, body)
	if err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "dispute resolved", result)
}
