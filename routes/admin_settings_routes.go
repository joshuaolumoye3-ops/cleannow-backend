package routes

import (
	"github.com/cleaners/cleannow-backend/controllers/admin"
	"github.com/gin-gonic/gin"
)

func RegisterAdminSettingsRoutes(rg *gin.RouterGroup) {
	settings := rg.Group("/settings")
	{
		settings.GET("", admin.GetAdminPlatformSettings)
		settings.PUT("", admin.UpdateAdminPlatformSettings)
	}
}
