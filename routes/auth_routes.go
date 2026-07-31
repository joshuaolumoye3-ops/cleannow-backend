package routes

import (
	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/gin-gonic/gin"
)

// RegisterAuthRoutes mounts all auth endpoints under the given router group.
// Expected to be called with a group like: router.Group("/api/v1/auth")
func RegisterAuthRoutes(rg *gin.RouterGroup) {
	// Public endpoints (no auth required)
	rg.POST("/register", controllers.Register)
	rg.POST("/verify-email", controllers.VerifyEmail)
	rg.POST("/resend-otp", controllers.ResendOTP)
	rg.POST("/login", controllers.Login)
	rg.POST("/refresh-token", controllers.RefreshToken)
	rg.POST("/forgot-password", controllers.ForgotPassword)
	rg.POST("/verify-reset-code", controllers.VerifyResetCode)
	rg.POST("/reset-password", controllers.ResetPassword)
	rg.POST("/google", controllers.GoogleLogin)
	rg.POST("/apple", controllers.AppleLogin)

	// Protected endpoints (auth required)
	rg.POST("/logout", controllers.Logout) // TODO: Add AuthMiddleware when ready
}
