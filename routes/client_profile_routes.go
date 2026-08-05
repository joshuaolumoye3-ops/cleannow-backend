package routes

import (
	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/cleaners/cleannow-backend/middleware"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/gin-gonic/gin"
)

// RegisterClientProfileRoutes mounts all client profile management endpoints.
func RegisterClientProfileRoutes(rg *gin.RouterGroup) {
	clientRoutes := rg.Group("/client")
	clientRoutes.Use(middleware.AuthMiddleware(), middleware.RequireRole(models.RoleClient))
	{
		// Profile endpoints
		clientRoutes.GET("/profile", controllers.GetClientProfile)
		clientRoutes.PUT("/profile", controllers.UpdateClientProfile)

		// Address endpoints
		clientRoutes.GET("/addresses", controllers.GetClientAddresses)
		clientRoutes.POST("/addresses", controllers.CreateAddress)
		clientRoutes.PUT("/addresses/:id", controllers.UpdateAddress)
		clientRoutes.DELETE("/addresses/:id", controllers.DeleteAddress)

		// Payment method endpoints
		clientRoutes.GET("/payment-methods", controllers.GetClientPaymentMethods)
		clientRoutes.POST("/payment-methods", controllers.CreatePaymentMethod)
		clientRoutes.POST("/payment-methods/checkout", controllers.CreateCardSetupSession)
		clientRoutes.DELETE("/payment-methods/:id", controllers.DeletePaymentMethod)
		clientRoutes.PUT("/payment-methods/:id/set-default", controllers.SetPaymentMethodDefault)
	}
}
