package routes

import (
	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/cleaners/cleannow-backend/middleware"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/gin-gonic/gin"
)

func RegisterRecurringRoutes(rg *gin.RouterGroup) {
	recurringRoutes := rg.Group("/recurring")
	recurringRoutes.Use(middleware.AuthMiddleware(), middleware.RequireRole(models.RoleClient))
	{
		recurringRoutes.GET(":series_id", controllers.GetRecurringSeries)
		recurringRoutes.PUT(":series_id/pause", controllers.PauseRecurringSeries)
		recurringRoutes.PUT(":series_id/resume", controllers.ResumeRecurringSeries)
		recurringRoutes.PUT(":series_id/edit-schedule", controllers.EditRecurringSchedule)
		recurringRoutes.DELETE(":series_id/cancel", controllers.CancelRecurringSeries)
		recurringRoutes.POST(":series_id/open-next", controllers.OpenNextRecurringOccurrence)
		recurringRoutes.PUT(":series_id/auto-fund", controllers.UpdateRecurringAutoFund)
	}
}
