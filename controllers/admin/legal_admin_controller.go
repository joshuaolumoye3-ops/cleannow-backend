package admin

import (
	"net/http"

	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type adminLegalUpdateRequest struct {
	Title       *string `json:"title" binding:"omitempty,min=1"`
	Content     *string `json:"content" binding:"omitempty,min=1"`
	IsPublished *bool   `json:"is_published"`
	Version     *int    `json:"version"`
}

type adminFAQListRequest struct {
	Category    string `form:"category"`
	IsPublished *bool  `form:"is_published"`
	Page        int    `form:"page,default=1"`
	Limit       int    `form:"limit,default=50"`
}

type adminFAQCreateRequest struct {
	Question     string `json:"question" binding:"required,min=1"`
	Answer       string `json:"answer" binding:"required,min=1"`
	Category     string `json:"category"`
	DisplayOrder *int   `json:"display_order" binding:"omitempty,gt=0"`
	IsPublished  *bool  `json:"is_published"`
}

type adminFAQUpdateRequest struct {
	Question     *string `json:"question" binding:"omitempty,min=1"`
	Answer       *string `json:"answer" binding:"omitempty,min=1"`
	Category     *string `json:"category" binding:"omitempty,min=1"`
	DisplayOrder *int    `json:"display_order" binding:"omitempty,gt=0"`
	IsPublished  *bool   `json:"is_published"`
}

func ListAdminLegalPages(c *gin.Context) {
	items, err := services.ListAdminLegalPages()
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "admin legal pages fetched", gin.H{"items": items})
}

func UpdateAdminLegalPage(c *gin.Context) {
	slug := c.Param("slug")
	if slug == "" {
		utils.BadRequest(c, "invalid legal page slug", nil)
		return
	}

	var req adminLegalUpdateRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	if req.Version != nil {
		utils.BadRequest(c, "version is a protected field and cannot be updated directly", nil)
		return
	}

	updated, err := services.UpdateAdminLegalPage(slug, services.LegalPageUpdateParams{
		Title:       req.Title,
		Content:     req.Content,
		IsPublished: req.IsPublished,
	})
	if err != nil {
		if err.Error() == "legal page not found" {
			utils.NotFound(c, err.Error())
			return
		}
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "legal page updated", gin.H{
		"id":           updated.ID,
		"slug":         updated.Slug,
		"title":        updated.Title,
		"version":      updated.Version,
		"is_published": updated.IsPublished,
		"updated_at":   updated.UpdatedAt,
	})
}

func ListAdminFAQs(c *gin.Context) {
	var req adminFAQListRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		utils.BadRequest(c, "invalid query parameters", utils.ValidationErrors(err))
		return
	}

	items, meta, err := services.ListAdminFAQs(req.Category, req.IsPublished, req.Page, req.Limit)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "admin faq fetched", gin.H{"items": items, "meta": meta})
}

func CreateAdminFAQ(c *gin.Context) {
	var req adminFAQCreateRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	item, err := services.CreateAdminFAQ(req.Question, req.Answer, req.Category, req.DisplayOrder, req.IsPublished)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusCreated, "faq created", item)
}

func UpdateAdminFAQ(c *gin.Context) {
	faqID := c.Param("id")
	if _, err := uuid.Parse(faqID); err != nil {
		utils.BadRequest(c, "invalid faq id", nil)
		return
	}

	var req adminFAQUpdateRequest
	if !controllers.BindJSON(c, &req) {
		return
	}

	item, err := services.UpdateAdminFAQ(faqID, services.FAQUpdateParams{
		Question:     req.Question,
		Answer:       req.Answer,
		Category:     req.Category,
		DisplayOrder: req.DisplayOrder,
		IsPublished:  req.IsPublished,
	})
	if err != nil {
		if err.Error() == "faq not found" {
			utils.NotFound(c, err.Error())
			return
		}
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "faq updated", item)
}

func DeleteAdminFAQ(c *gin.Context) {
	faqID := c.Param("id")
	if _, err := uuid.Parse(faqID); err != nil {
		utils.BadRequest(c, "invalid faq id", nil)
		return
	}

	if err := services.DeleteAdminFAQ(faqID); err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}

	utils.Success(c, http.StatusOK, "faq deleted", nil)
}
