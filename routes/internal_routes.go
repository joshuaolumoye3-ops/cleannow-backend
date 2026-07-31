package routes

import (
	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/cleaners/cleannow-backend/middleware"
	"github.com/gin-gonic/gin"
)

// RegisterInternalRoutes mounts internal endpoints under a router group.
func RegisterInternalRoutes(rg *gin.RouterGroup) {
	internal := rg.Group("/internal")
	internal.Use(middleware.InternalAuthMiddleware())
	{
		internal.POST("/matching/trigger/:booking_id", controllers.InternalTriggerMatching)
		internal.POST("/matching/sweep-expired", controllers.InternalSweepExpired)
	}
}
