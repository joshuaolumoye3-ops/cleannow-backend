package routes

import (
	"github.com/cleaners/cleannow-backend/controllers/admin"
	"github.com/gin-gonic/gin"
)

func RegisterAdminLegalRoutes(rg *gin.RouterGroup) {
	rg.GET("/legal", admin.ListAdminLegalPages)
	rg.PUT("/legal/:slug", admin.UpdateAdminLegalPage)

	faq := rg.Group("/faq")
	{
		faq.GET("", admin.ListAdminFAQs)
		faq.POST("", admin.CreateAdminFAQ)
		faq.PUT(":id", admin.UpdateAdminFAQ)
		faq.DELETE(":id", admin.DeleteAdminFAQ)
	}
}
