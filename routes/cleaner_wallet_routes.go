package routes

import (
	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/cleaners/cleannow-backend/middleware"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/gin-gonic/gin"
)

// RegisterCleanerWalletRoutes registers the cleaner wallet and payout endpoints.
func RegisterCleanerWalletRoutes(rg *gin.RouterGroup) {
	group := rg.Group("/cleaner")
	group.Use(middleware.AuthMiddleware(), middleware.RequireRole(models.RoleCleaner))
	{
		group.GET("/wallet", controllers.GetCleanerWallet)
		group.GET("/wallet/transactions", controllers.GetCleanerWalletTransactions)
		group.GET("/wallet/transactions/:id", controllers.GetCleanerWalletTransactionDetail)
		group.GET("/payouts/withdrawal-info", controllers.GetPayoutWithdrawalInfo)
		group.POST("/payouts/request", controllers.RequestPayout)
		group.GET("/payouts", controllers.GetCleanerPayouts)
		group.GET("/payouts/:id", controllers.GetCleanerPayoutDetail)
		group.POST("/payouts/stripe/onboard", controllers.StartCleanerStripeOnboarding)
		group.GET("/payouts/stripe/status", controllers.GetCleanerStripeStatus)
	}
}
