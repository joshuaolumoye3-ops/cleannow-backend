package routes

import (
	"github.com/cleaners/cleannow-backend/controllers/admin"
	"github.com/gin-gonic/gin"
)

func RegisterAdminDisputeRoutes(rg *gin.RouterGroup) {
	disputes := rg.Group("/disputes")
	{
		disputes.GET("", admin.ListAdminDisputes)
		disputes.GET(":id", admin.GetAdminDispute)
		disputes.POST(":id/resolve", admin.ResolveAdminDispute)
	}
}
