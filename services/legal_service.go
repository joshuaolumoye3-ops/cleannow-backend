package services

import (
	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/models"
)

func GetLegalPageBySlug(slug string) (*models.LegalPage, error) {
	var page models.LegalPage
	if err := database.DB.Where("slug = ? AND is_published = ?", slug, true).First(&page).Error; err != nil {
		return nil, err
	}
	return &page, nil
}

func ListFAQs(categoryFilter *string, groupByCategory bool) (interface{}, error) {
	db := database.DB
	query := db.Model(&models.FAQ{}).Where("is_published = ?", true)
	if categoryFilter != nil {
		query = query.Where("category = ?", *categoryFilter)
	}

	var faqs []models.FAQ
	if err := query.Order("display_order asc, created_at asc").Find(&faqs).Error; err != nil {
		return nil, err
	}

	flat := make([]map[string]interface{}, 0, len(faqs))
	for _, faq := range faqs {
		flat = append(flat, map[string]interface{}{
			"id":            faq.ID.String(),
			"question":      faq.Question,
			"answer":        faq.Answer,
			"category":      faq.Category,
			"display_order": faq.DisplayOrder,
			"created_at":    faq.CreatedAt,
			"updated_at":    faq.UpdatedAt,
		})
	}

	if !groupByCategory {
		return flat, nil
	}

	grouped := map[string][]map[string]interface{}{}
	for _, item := range flat {
		category := item["category"].(string)
		grouped[category] = append(grouped[category], item)
	}

	return grouped, nil
}
