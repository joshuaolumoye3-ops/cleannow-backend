package routes

import (
	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/cleaners/cleannow-backend/middleware"
	"github.com/gin-gonic/gin"
)

// RegisterNotificationRoutes registers notification inbox and settings endpoints for all authenticated users.
func RegisterNotificationRoutes(rg *gin.RouterGroup) {
	notifGroup := rg.Group("/notifications")
	notifGroup.Use(middleware.AuthMiddleware())
	{
		notifGroup.GET("", controllers.GetNotifications)
		notifGroup.POST("/push-token", controllers.RegisterPushToken)
		notifGroup.PUT("/read-all", controllers.MarkAllNotificationsRead)
		notifGroup.PUT("/:id/read", controllers.MarkNotificationRead)
	}

	settingsGroup := rg.Group("")
	settingsGroup.Use(middleware.AuthMiddleware())
	{
		settingsGroup.PUT("/notification-settings", controllers.UpdateNotificationSettings)
	}
}
