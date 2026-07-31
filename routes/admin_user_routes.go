package routes

import (
	"github.com/cleaners/cleannow-backend/controllers/admin"
	"github.com/gin-gonic/gin"
)

func RegisterAdminUserRoutes(rg *gin.RouterGroup) {
	users := rg.Group("/users")
	{
		users.GET("", admin.ListAdminUsers)
		users.POST("", admin.CreateAdminUser)
		users.GET(":id", admin.GetAdminUser)
		users.PUT(":id", admin.UpdateAdminUser)
		users.DELETE(":id", admin.DeleteAdminUser)
	}
}
