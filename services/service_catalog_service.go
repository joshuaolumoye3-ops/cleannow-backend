package services

import (
	"fmt"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
)

// ServiceSummary is a public representation of a service with an extras count.
type ServiceSummary struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	DeutschName *string `json:"deutsch_service_name,omitempty"`
	DeutschDesc *string `json:"deutsch_description,omitempty"`
	Description *string `json:"description,omitempty"`
	BasePrice   int64   `json:"base_price"`
	IconURL     *string `json:"icon_url,omitempty"`
	Category    *string `json:"category,omitempty"`
	IsActive    bool    `json:"is_active"`
	ExtrasCount int64   `json:"extras_count"`
}

// ServiceExtraSummary is a public representation of a service extra.
type ServiceExtraSummary struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	DeutschName *string `json:"deutsch_extra_name,omitempty"`
	Description *string `json:"description,omitempty"`
	Price       int64   `json:"price"`
	IsActive    bool    `json:"is_active"`
}

// ListActiveServices returns active services with an extras count.
func ListActiveServices() ([]ServiceSummary, error) {
	var services []models.Service
	if err := database.DB.Where("is_active = ?", true).
		Order("display_order ASC").
		Find(&services).Error; err != nil {
		return nil, fmt.Errorf("listing services: %w", err)
	}

	result := make([]ServiceSummary, 0, len(services))
	for _, svc := range services {
		var count int64
		if err := database.DB.Model(&models.ServiceExtra{}).
			Where("service_id = ? AND is_active = ?", svc.ID, true).
			Count(&count).Error; err != nil {
			return nil, fmt.Errorf("counting extras for service %s: %w", svc.ID, err)
		}

		result = append(result, ServiceSummary{
			ID:          svc.ID.String(),
			Name:        svc.Name,
			DeutschName: svc.DeutschServiceName,
			DeutschDesc: svc.DeutschDescription,
			Description: svc.Description,
			BasePrice:   svc.BasePrice,
			IconURL:     svc.IconURL,
			Category:    svc.Category,
			IsActive:    svc.IsActive,
			ExtrasCount: count,
		})
	}

	return result, nil
}

// ListActiveExtrasForService returns active extras for a service.
// If the service is inactive or does not exist, it returns an empty slice rather than a 404.
// This is intentional: the public catalog should treat "no extras available" as a valid result.
func ListActiveExtrasForService(serviceID uuid.UUID) ([]ServiceExtraSummary, error) {
	var service models.Service
	if err := database.DB.Where("id = ? AND is_active = ?", serviceID, true).First(&service).Error; err != nil {
		// service missing or inactive => return empty result, not an error
		return []ServiceExtraSummary{}, nil
	}

	var extras []models.ServiceExtra
	if err := database.DB.Where("service_id = ? AND is_active = ?", serviceID, true).
		Order("display_order ASC").
		Find(&extras).Error; err != nil {
		return nil, fmt.Errorf("listing extras: %w", err)
	}

	result := make([]ServiceExtraSummary, len(extras))
	for i, extra := range extras {
		result[i] = ServiceExtraSummary{
			ID:          extra.ID.String(),
			Name:        extra.Name,
			DeutschName: extra.DeutschExtraName,
			Description: extra.Description,
			Price:       extra.Price,
			IsActive:    extra.IsActive,
		}
	}

	return result, nil
}
