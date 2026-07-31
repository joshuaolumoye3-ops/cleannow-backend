package routes

import (
	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/cleaners/cleannow-backend/middleware"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/gin-gonic/gin"
)

func RegisterClientOnboardingRoutes(rg *gin.RouterGroup) {
	onboarding := rg.Group("/client/onboarding")
	onboarding.Use(middleware.AuthMiddleware(), middleware.RequireRole(models.RoleClient))
	{
		onboarding.POST("/address", controllers.AddAddressOnboarding)
		onboarding.POST("/property-type", controllers.AddPropertyTypeOnboarding)
		onboarding.POST("/payment-method", controllers.AddPaymentMethodOnboarding)
		onboarding.GET("/status", controllers.GetOnboardingStatus)
		onboarding.GET("/profile", controllers.GetClientProfile)
	}
}
