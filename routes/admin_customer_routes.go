package routes

import (
	"github.com/cleaners/cleannow-backend/controllers/admin"
	"github.com/gin-gonic/gin"
)

func RegisterAdminCustomerRoutes(rg *gin.RouterGroup) {
	customers := rg.Group("/customers")
	{
		customers.GET("", admin.ListAdminCustomers)
		customers.GET(":id", admin.GetAdminCustomer)
		customers.POST(":id/message", admin.MessageAdminCustomer)
		customers.PUT(":id/suspend", admin.SuspendAdminCustomer)
		customers.PUT(":id/unsuspend", admin.UnsuspendAdminCustomer)
		customers.DELETE(":id", admin.DeleteAdminCustomer)
	}
}
