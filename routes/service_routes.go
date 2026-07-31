package routes

import (
	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/gin-gonic/gin"
)

// RegisterServiceRoutes mounts public service catalog endpoints.
func RegisterServiceRoutes(rg *gin.RouterGroup) {
	servicesGroup := rg.Group("/services")
	{
		servicesGroup.GET("", controllers.ListServices)
		servicesGroup.GET("/:id/extras", controllers.ListServiceExtras)
	}
}
