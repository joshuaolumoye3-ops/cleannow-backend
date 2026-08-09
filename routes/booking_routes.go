package routes

import (
	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/cleaners/cleannow-backend/middleware"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/gin-gonic/gin"
)

func RegisterBookingRoutes(rg *gin.RouterGroup) {
	bookingRoutes := rg.Group("/bookings")
	bookingRoutes.Use(middleware.AuthMiddleware(), middleware.RequireRole(models.RoleClient))
	{
		bookingRoutes.POST("", controllers.CreateBooking)
		bookingRoutes.GET("config", controllers.GetBookingConfig)
		bookingRoutes.POST(":id/calculate-price", controllers.CalculateBookingPrice)
		bookingRoutes.POST(":id/apply-promo", controllers.ApplyPromo)
		bookingRoutes.POST(":id/pay", controllers.PayBooking)
		bookingRoutes.GET("", controllers.ListBookings)
		bookingRoutes.GET(":id", controllers.GetBooking)
		bookingRoutes.GET(":id/tracking", controllers.GetBookingTracking)
		bookingRoutes.GET(":id/available-extras", controllers.GetBookingAvailableExtras)
		bookingRoutes.PUT(":id/modify", controllers.ModifyBooking)
		bookingRoutes.POST(":id/refund-account-details", controllers.SubmitRefundAccountDetails)
		bookingRoutes.DELETE(":id/cancel", controllers.CancelBooking)
		bookingRoutes.GET(":id/cancellation-preview", controllers.GetCancellationPreview)
		bookingRoutes.POST(":id/review", controllers.ReviewBooking)
		bookingRoutes.GET(":id/job-progress", controllers.GetBookingJobProgress)
		bookingRoutes.POST(":id/dispute-task", controllers.DisputeBookingTask)
		bookingRoutes.POST(":id/approve-completion", controllers.ApproveBookingCompletion)
	}
}
