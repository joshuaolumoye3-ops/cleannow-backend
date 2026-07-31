package routes

import (
	"github.com/cleaners/cleannow-backend/controllers/admin"
	"github.com/gin-gonic/gin"
)

func RegisterAdminNotificationRoutes(rg *gin.RouterGroup) {
	notifications := rg.Group("/notifications")
	{
		notifications.POST("/send", admin.SendAdminNotificationBroadcast)
		notifications.GET("/history", admin.ListAdminNotificationHistory)
	}
}
