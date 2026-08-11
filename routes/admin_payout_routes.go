package routes

import (
	"github.com/cleaners/cleannow-backend/controllers/admin"
	"github.com/gin-gonic/gin"
)

func RegisterAdminPayoutRoutes(rg *gin.RouterGroup) {
	payouts := rg.Group("/payouts")
	{
		payouts.GET("", admin.ListAdminPayouts)
		payouts.GET(":id", admin.GetAdminPayout)
		payouts.POST("/trigger-all", admin.TriggerAllAdminPayouts)
		payouts.POST(":id/release", admin.ReleaseAdminPayout)
		payouts.PUT(":id/hold", admin.HoldAdminPayout)
		payouts.POST(":id/unhold", admin.UnholdAdminPayout)
	}
}
