package routes

import (
	"github.com/cleaners/cleannow-backend/middleware"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/cleaners/cleannow-backend/websocket"
	"github.com/gin-gonic/gin"
)

// SetupRoutes initializes all route groups and handlers.
func SetupRoutes(engine *gin.Engine, hub *websocket.Hub) {
	// Health check endpoint
	engine.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})

	// API v1 group
	v1 := engine.Group("/api/v1")

	// Auth routes
	authRoutes := v1.Group("/auth")
	RegisterAuthRoutes(authRoutes)

	// Client onboarding routes
	RegisterClientOnboardingRoutes(v1)

	// Client profile routes
	RegisterClientProfileRoutes(v1)

	// Public service catalog routes
	RegisterServiceRoutes(v1)

	// Client booking routes
	RegisterBookingRoutes(v1)

	// Admin routes (admin role)
	adminGroup := v1.Group("/admin")
	adminGroup.Use(middleware.AuthMiddleware(), middleware.RequireRole(models.RoleAdmin))
	RegisterAdminDashboardRoutes(adminGroup)
	RegisterAdminBookingRoutes(adminGroup)
	RegisterAdminDisputeRoutes(adminGroup)
	RegisterAdminCleanerRoutes(adminGroup)
	RegisterAdminCustomerRoutes(adminGroup)
	RegisterAdminRevenueRoutes(adminGroup)
	RegisterAdminServiceRoutes(adminGroup)
	RegisterAdminCommissionRoutes(adminGroup)
	RegisterAdminPayoutRoutes(adminGroup)
	RegisterAdminRefundRoutes(adminGroup)
	RegisterAdminNotificationRoutes(adminGroup)
	RegisterAdminLegalRoutes(adminGroup)
	RegisterAdminReportRoutes(adminGroup)
	RegisterAdminSettingsRoutes(adminGroup)
	RegisterAdminUserRoutes(adminGroup)

	// Cleaner onboarding routes (cleaner role)
	RegisterCleanerOnboardingRoutes(v1)

	// Cleaner job actions routes (cleaner role)
	RegisterCleanerJobRoutes(v1)

	// Cleaner wallet & payouts routes (cleaner role)
	RegisterCleanerWalletRoutes(v1)

	// Notification inbox and settings routes (authenticated users)
	RegisterNotificationRoutes(v1)

	// Booking chat routes (client + cleaner participants)
	RegisterChatRoutes(v1, engine, hub)

	// Client recurring booking endpoints
	RegisterRecurringRoutes(v1)

	// publicGroup has no auth middleware so public endpoints can be mounted there.
	publicGroup := engine.Group("/api/v1")
	RegisterCleanerProfileRoutes(v1, publicGroup)
	RegisterReviewRoutes(publicGroup)
	RegisterLegalRoutes(publicGroup)
	RegisterInternalRoutes(v1)

	// Webhook routes (mounted on engine separately)
	RegisterWebhookRoutes(engine)
}
