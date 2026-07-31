package services

import (
	"errors"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type LegalPageUpdateParams struct {
	Title       *string
	Content     *string
	IsPublished *bool
}

type FAQUpdateParams struct {
	Question     *string
	Answer       *string
	Category     *string
	DisplayOrder *int
	IsPublished  *bool
}

func ListAdminLegalPages() ([]map[string]interface{}, error) {
	var pages []models.LegalPage
	if err := database.DB.Order("slug asc").Find(&pages).Error; err != nil {
		return nil, err
	}

	items := make([]map[string]interface{}, 0, len(pages))
	for _, page := range pages {
		items = append(items, map[string]interface{}{
			"id":           page.ID,
			"slug":         page.Slug,
			"title":        page.Title,
			"version":      page.Version,
			"is_published": page.IsPublished,
			"updated_at":   page.UpdatedAt,
		})
	}
	return items, nil
}

func UpdateAdminLegalPage(slug string, req LegalPageUpdateParams) (*models.LegalPage, error) {
	var page models.LegalPage
	if err := database.DB.First(&page, "slug = ?", slug).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("legal page not found")
		}
		return nil, err
	}

	updates := map[string]interface{}{}
	if req.Title != nil {
		updates["title"] = *req.Title
	}
	if req.IsPublished != nil {
		updates["is_published"] = *req.IsPublished
	}
	if req.Content != nil {
		updates["content"] = *req.Content
		updates["version"] = page.Version + 1
	}

	if len(updates) == 0 {
		return &page, nil
	}

	if err := database.DB.Model(&page).Updates(updates).Error; err != nil {
		return nil, err
	}

	if err := database.DB.First(&page, "id = ?", page.ID).Error; err != nil {
		return nil, err
	}

	return &page, nil
}

func ListAdminFAQs(category string, isPublished *bool, page, limit int) ([]map[string]interface{}, map[string]interface{}, error) {
	if page < 1 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}

	query := database.DB.Model(&models.FAQ{})
	if category != "" {
		query = query.Where("category = ?", category)
	}
	if isPublished != nil {
		query = query.Where("is_published = ?", *isPublished)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, nil, err
	}

	var faqs []models.FAQ
	if err := query.Order("display_order asc").Offset((page - 1) * limit).Limit(limit).Find(&faqs).Error; err != nil {
		return nil, nil, err
	}

	items := make([]map[string]interface{}, 0, len(faqs))
	for _, faq := range faqs {
		items = append(items, map[string]interface{}{
			"id":            faq.ID,
			"question":      faq.Question,
			"answer":        faq.Answer,
			"category":      faq.Category,
			"display_order": faq.DisplayOrder,
			"is_published":  faq.IsPublished,
			"created_at":    faq.CreatedAt,
			"updated_at":    faq.UpdatedAt,
		})
	}

	meta := map[string]interface{}{
		"total":       total,
		"page":        page,
		"limit":       limit,
		"total_pages": (total + int64(limit) - 1) / int64(limit),
	}

	return items, meta, nil
}

func CreateAdminFAQ(question, answer, category string, displayOrder *int, isPublished *bool) (*models.FAQ, error) {
	faq := &models.FAQ{
		Question:    question,
		Answer:      answer,
		Category:    category,
		IsPublished: true,
	}

	if isPublished != nil {
		faq.IsPublished = *isPublished
	}

	if displayOrder != nil {
		faq.DisplayOrder = *displayOrder
	} else {
		var maxOrder int
		if err := database.DB.Model(&models.FAQ{}).
			Where("category = ?", category).
			Select("COALESCE(MAX(display_order),0)").Scan(&maxOrder).Error; err != nil {
			return nil, err
		}
		faq.DisplayOrder = maxOrder + 1
	}

	if err := database.DB.Create(faq).Error; err != nil {
		return nil, err
	}
	return faq, nil
}

func UpdateAdminFAQ(faqID string, params FAQUpdateParams) (*models.FAQ, error) {
	id, err := uuid.Parse(faqID)
	if err != nil {
		return nil, errors.New("invalid faq id")
	}

	var faq models.FAQ
	if err := database.DB.First(&faq, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("faq not found")
		}
		return nil, err
	}

	updates := map[string]interface{}{}
	if params.Question != nil {
		updates["question"] = *params.Question
	}
	if params.Answer != nil {
		updates["answer"] = *params.Answer
	}
	if params.Category != nil {
		updates["category"] = *params.Category
	}
	if params.DisplayOrder != nil {
		updates["display_order"] = *params.DisplayOrder
	}
	if params.IsPublished != nil {
		updates["is_published"] = *params.IsPublished
	}

	if len(updates) == 0 {
		return &faq, nil
	}

	if err := database.DB.Model(&faq).Updates(updates).Error; err != nil {
		return nil, err
	}

	if err := database.DB.First(&faq, "id = ?", faq.ID).Error; err != nil {
		return nil, err
	}

	return &faq, nil
}

func DeleteAdminFAQ(faqID string) error {
	id, err := uuid.Parse(faqID)
	if err != nil {
		return errors.New("invalid faq id")
	}

	if err := database.DB.Delete(&models.FAQ{}, "id = ?", id).Error; err != nil {
		return err
	}
	return nil
}
