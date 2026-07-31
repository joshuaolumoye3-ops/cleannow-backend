package routes

import (
	"github.com/cleaners/cleannow-backend/controllers/admin"
	"github.com/gin-gonic/gin"
)

func RegisterAdminCommissionRoutes(rg *gin.RouterGroup) {
	commission := rg.Group("/commission")
	{
		commission.GET("", admin.GetAdminCommission)
		commission.PUT("", admin.UpdateAdminCommission)
	}
}
