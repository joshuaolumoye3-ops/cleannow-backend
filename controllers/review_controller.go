package controllers

import (
	"net/http"
	"strconv"

	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func GetCleanerPublicReviews(c *gin.Context) {
	idStr := c.Param("id")
	cleanerID, err := uuid.Parse(idStr)
	if err != nil {
		utils.BadRequest(c, "invalid cleaner id", nil)
		return
	}

	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil || page < 1 {
		utils.BadRequest(c, "page must be a positive integer", nil)
		return
	}

	limit, err := strconv.Atoi(c.DefaultQuery("limit", "10"))
	if err != nil || limit < 1 {
		utils.BadRequest(c, "limit must be a positive integer", nil)
		return
	}

	var ratingFilter *int
	if q := c.Query("rating"); q != "" {
		r, err := strconv.Atoi(q)
		if err != nil || r < 1 || r > 5 {
			utils.BadRequest(c, "rating must be an integer between 1 and 5", nil)
			return
		}
		ratingFilter = &r
	}

	reviews, meta, err := services.GetReviewsForCleaner(cleanerID, page, limit, ratingFilter)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "reviews retrieved", map[string]interface{}{"data": reviews, "meta": meta})
}
