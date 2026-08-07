package routes

import (
	"github.com/cleaners/cleannow-backend/controllers/admin"
	"github.com/gin-gonic/gin"
)

func RegisterAdminBookingRoutes(rg *gin.RouterGroup) {
	bookings := rg.Group("/bookings")
	{
		bookings.GET("", admin.ListAdminBookings)
		bookings.GET(":id", admin.GetAdminBooking)
		bookings.POST(":id/override-status", admin.OverrideBookingStatus)
		bookings.POST(":id/override-cleaner", admin.OverrideBookingCleaner)
		bookings.POST(":id/force-cancel", admin.ForceCancelBooking)
		bookings.POST(":id/issue-refund", admin.IssueBookingRefund)
		bookings.POST(":id/delete", admin.DeleteBooking)
		bookings.POST(":id/request-refund-details", admin.RequestBookingRefundDetails)
	}
}
