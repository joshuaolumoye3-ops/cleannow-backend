package routes

import (
	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/cleaners/cleannow-backend/middleware"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/gin-gonic/gin"
)

// RegisterCleanerProfileRoutes registers protected cleaner profile routes and public profile endpoint.
// rProtected is the /api/v1 group (no auth applied globally); rPublic is the public group (no auth).
func RegisterCleanerProfileRoutes(rProtected *gin.RouterGroup, rPublic *gin.RouterGroup) {
	// Protected cleaner routes (require auth + cleaner role)
	p := rProtected.Group("/cleaner")
	p.Use(middleware.AuthMiddleware())
	p.Use(middleware.RequireRole(models.RoleCleaner))

	p.GET("/profile", controllers.GetOwnCleanerProfile)
	p.PUT("/profile", controllers.UpdateCleanerProfile)
	p.PUT("/availability", controllers.UpdateAvailability)
	p.PUT("/services", controllers.UpdateServices)
	p.GET("/reviews", controllers.GetCleanerReviews)

	// Public route: no auth
	pub := rPublic.Group("/cleaner")
	pub.GET("/profile/public/:id", controllers.GetPublicCleanerProfile)
}
