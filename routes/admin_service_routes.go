package routes

import (
	"github.com/cleaners/cleannow-backend/controllers/admin"
	"github.com/gin-gonic/gin"
)

func RegisterAdminServiceRoutes(rg *gin.RouterGroup) {
	services := rg.Group("/services")
	{
		services.GET("", admin.ListAdminServices)
		services.POST("", admin.CreateAdminService)
		services.PUT(":id", admin.UpdateAdminService)
		services.DELETE(":id", admin.DeleteAdminService)
	}

	extras := rg.Group("/extras")
	{
		extras.GET("", admin.ListAdminExtras)
		extras.POST("", admin.CreateAdminExtra)
		extras.PUT(":id", admin.UpdateAdminExtra)
		extras.DELETE(":id", admin.DeleteAdminExtra)
	}
}
