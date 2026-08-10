package routes

import (
	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/cleaners/cleannow-backend/middleware"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/gin-gonic/gin"
)

func RegisterCleanerJobRoutes(rg *gin.RouterGroup) {
	group := rg.Group("/cleaner")
	group.Use(middleware.AuthMiddleware(), middleware.RequireRole(models.RoleCleaner))
	{
		group.GET("/jobs/available", controllers.GetAvailableJobs)
		group.GET("/jobs/available/:id", controllers.GetAvailableJobDetail)
		group.POST("/jobs/:id/accept", controllers.AcceptJob)
		group.POST("/jobs/:id/decline", controllers.DeclineJob)
		group.GET("/jobs", controllers.GetCleanerJobs)
		group.GET("/jobs/:id", controllers.GetCleanerJobDetail)
		group.GET("/jobs/recurring/:seriesId", controllers.GetCleanerRecurringTimeline)
		group.POST("/jobs/:id/mark-arrived", controllers.MarkJobArrived)
		group.POST("/jobs/:id/sync-checklist", controllers.SyncJobChecklistProgress)
		group.POST("/jobs/:id/approve-checklist", controllers.ApproveJobChecklistProgress)
		group.POST("/jobs/:id/start", controllers.StartJob)
		group.POST("/jobs/:id/complete", controllers.CompleteJob)
		group.POST("/jobs/:id/upload-photo", controllers.UploadJobPhoto)
		group.POST("/jobs/:id/upload-media", controllers.UploadJobMedia)
		group.DELETE("/jobs/:id/photos/:photoId", controllers.DeleteJobPhoto)
		group.PUT("/location", controllers.UpsertCleanerLocation)
	}
}
