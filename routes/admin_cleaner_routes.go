package routes

import (
	"github.com/cleaners/cleannow-backend/controllers/admin"
	"github.com/gin-gonic/gin"
)

func RegisterAdminCleanerRoutes(rg *gin.RouterGroup) {
	cleaners := rg.Group("/cleaners")
	{
		cleaners.GET("", admin.ListAdminCleaners)
		cleaners.GET(":id", admin.GetAdminCleaner)
		cleaners.GET(":id/verify", admin.GetAdminCleanerDocuments)
		cleaners.PUT(":id/approve", admin.ApproveAdminCleaner)
		cleaners.PUT(":id/reject", admin.RejectAdminCleaner)
		cleaners.PUT(":id/suspend", admin.SuspendAdminCleaner)
		cleaners.PUT(":id/unsuspend", admin.UnsuspendAdminCleaner)
		cleaners.PUT(":id/adjust-commission", admin.AdjustAdminCleanerCommission)
		cleaners.POST(":id/reassign-jobs", admin.ReassignAdminCleanerJobs)
		cleaners.DELETE(":id", admin.DeleteAdminCleaner)
	}
}
