package routes

import (
	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/cleaners/cleannow-backend/middleware"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/gin-gonic/gin"
)

// RegisterCleanerOnboardingRoutes registers endpoints for cleaner onboarding.
func RegisterCleanerOnboardingRoutes(rg *gin.RouterGroup) {
	group := rg.Group("/cleaner/onboarding")
	group.Use(middleware.AuthMiddleware(), middleware.RequireRole(models.RoleCleaner))
	{
		group.POST("/personal-details", controllers.CleanerPersonalDetails)
		group.POST("/contact-address", controllers.CleanerContactAddress)
		group.POST("/services", controllers.CleanerServices)
		group.POST("/availability", controllers.CleanerAvailability)
		group.POST("/bank-details", controllers.CleanerBankDetails)
		group.POST("/documents/upload", controllers.CleanerUploadDocument)
		group.GET("/documents", controllers.CleanerGetDocuments)
		group.POST("/submit-for-review", controllers.CleanerSubmitForReview)
		group.GET("/status", controllers.CleanerOnboardingStatus)
	}
}
