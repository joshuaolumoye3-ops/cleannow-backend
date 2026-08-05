package routes

import (
	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/cleaners/cleannow-backend/middleware"
	"github.com/gin-gonic/gin"
)

// RegisterWebhookRoutes mounts webhook endpoints directly on the engine (no JWT).
func RegisterWebhookRoutes(engine *gin.Engine) {
	// Payment webhooks
	engine.POST("/api/v1/webhooks/payment/flutterwave", middleware.VerifyFlutterwaveSignature(), controllers.HandleFlutterwaveWebhook)
	engine.POST("/api/v1/webhooks/payment/paystack", middleware.VerifyPaystackSignature(), controllers.HandlePaystackWebhook)
	// Stripe verifies its own signature inside the handler (it needs the
	// raw, untouched body to compute the HMAC), so no signature middleware
	// is attached here.
	engine.POST("/api/v1/webhooks/payment/stripe", controllers.HandleStripeWebhook)
}
