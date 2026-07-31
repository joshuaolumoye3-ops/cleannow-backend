package routes

import (
	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/gin-gonic/gin"
)

func RegisterLegalRoutes(rg *gin.RouterGroup) {
	legalGroup := rg.Group("/legal")
	{
		legalGroup.GET("/:slug", controllers.GetLegalPage)
	}

	faqGroup := rg.Group("/faq")
	{
		faqGroup.GET("", controllers.ListFAQs)
	}
}
