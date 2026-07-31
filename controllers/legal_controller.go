package controllers

import (
	"net/http"

	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
)

func GetLegalPage(c *gin.Context) {
	slug := c.Param("slug")
	if slug == "" {
		utils.BadRequest(c, "slug is required", nil)
		return
	}

	page, err := services.GetLegalPageBySlug(slug)
	if err != nil {
		utils.NotFound(c, "legal page not found")
		return
	}

	utils.Success(c, http.StatusOK, "legal page retrieved", page)
}

func ListFAQs(c *gin.Context) {
	category := c.Query("category")
	var categoryFilter *string
	if category != "" {
		categoryFilter = &category
	}

	groupByCategory := c.Query("group_by_category") == "true"

	faqs, err := services.ListFAQs(categoryFilter, groupByCategory)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "faq entries retrieved", faqs)
}
