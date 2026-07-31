package routes

import (
	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/gin-gonic/gin"
)

func RegisterReviewRoutes(rg *gin.RouterGroup) {
	rg.GET("/cleaners/:id/reviews", controllers.GetCleanerPublicReviews)
}
