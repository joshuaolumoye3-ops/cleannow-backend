package routes

import (
	"github.com/cleaners/cleannow-backend/controllers/admin"
	"github.com/gin-gonic/gin"
)

func RegisterAdminRefundRoutes(rg *gin.RouterGroup) {
	refunds := rg.Group("/refunds")
	{
		refunds.GET("", admin.ListAdminRefunds)
		refunds.GET(":id", admin.GetAdminRefund)
		refunds.POST(":id/approve", admin.ApproveAdminRefund)
		refunds.POST(":id/reject", admin.RejectAdminRefund)
	}
}
