package services

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type adminServiceListRow struct {
	ID           uuid.UUID      `json:"id"`
	Name         string         `json:"name"`
	Description  *string        `json:"description"`
	DeutschName  *string        `json:"deutsch_service_name"`
	DeutschDesc  *string        `json:"deutsch_description"`
	BasePrice    int64          `json:"base_price"`
	IconURL      *string        `json:"icon_url"`
	Category     *string        `json:"category"`
	IsActive     bool           `json:"is_active"`
	DisplayOrder int            `json:"display_order"`
	ExtrasCount  int            `json:"extras_count"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `json:"-"`
}

type adminExtraListRow struct {
	ID           uuid.UUID      `json:"id"`
	ServiceID    uuid.UUID      `json:"service_id"`
	ServiceName  *string        `json:"service_name"`
	Name         string         `json:"name"`
	Description  *string        `json:"description"`
	DeutschName  *string        `json:"deutsch_extra_name"`
	Price        int64          `json:"price"`
	IsActive     bool           `json:"is_active"`
	DisplayOrder int            `json:"display_order"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `json:"-"`
}

type ServiceUpdateParams struct {
	Name         *string
	Description  *string
	BasePrice    *int64
	IconURL      *string
	Category     *string
	IsActive     *bool
	DisplayOrder *int
	DeutschName  *string
	DeutschDesc  *string
}

type ExtraUpdateParams struct {
	Name         *string
	Description  *string
	Price        *int64
	IsActive     *bool
	DisplayOrder *int
	DeutschName  *string
}

func ListAdminServices(search string, includeDeleted bool, page, limit int) ([]map[string]interface{}, map[string]interface{}, error) {
	if page < 1 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	query := database.DB.Model(&models.Service{}).
		Select("services.id, services.name, services.description, services.deutsch_service_name, services.deutsch_description, services.base_price, services.icon_url, services.category, services.is_active, services.display_order, services.created_at, services.updated_at, services.deleted_at, COALESCE((SELECT COUNT(*) FROM service_extras WHERE service_extras.service_id = services.id AND service_extras.deleted_at IS NULL), 0) AS extras_count")

	if includeDeleted {
		query = query.Unscoped()
	}
	if search != "" {
		query = query.Where("LOWER(services.name) LIKE ?", "%"+strings.ToLower(search)+"%")
	}
	if !includeDeleted {
		query = query.Where("services.deleted_at IS NULL")
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, nil, err
	}

	var rows []adminServiceListRow
	if err := query.Order("services.display_order asc, services.created_at desc").Offset((page - 1) * limit).Limit(limit).Scan(&rows).Error; err != nil {
		return nil, nil, err
	}

	items := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		items = append(items, map[string]interface{}{
			"id":                   row.ID,
			"name":                 row.Name,
			"description":          row.Description,
			"deutsch_service_name": row.DeutschName,
			"deutsch_description":  row.DeutschDesc,
			"base_price":           row.BasePrice,
			"icon_url":             row.IconURL,
			"category":             row.Category,
			"is_active":            row.IsActive,
			"is_deleted":           row.DeletedAt.Valid,
			"display_order":        row.DisplayOrder,
			"extras_count":         row.ExtrasCount,
			"created_at":           row.CreatedAt,
			"updated_at":           row.UpdatedAt,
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

func CreateAdminService(name string, description *string, basePrice int64, iconURL, category *string, displayOrder *int, deutschName, deutschDesc *string) (map[string]interface{}, error) {
	var existing models.Service
	if err := database.DB.Unscoped().Where("name = ?", name).First(&existing).Error; err == nil {
		return nil, errors.New("service name already exists")
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	order := 0
	if displayOrder != nil {
		order = *displayOrder
	} else {
		if err := database.DB.Model(&models.Service{}).
			Where("is_active = ? AND deleted_at IS NULL", true).
			Select("COALESCE(MAX(display_order), 0)").
			Scan(&order).Error; err != nil {
			return nil, err
		}
		order++
	}

	service := &models.Service{
		Name:               name,
		Description:        description,
		DeutschServiceName: deutschName,
		DeutschDescription: deutschDesc,
		BasePrice:          basePrice,
		IconURL:            iconURL,
		Category:           category,
		IsActive:           true,
		DisplayOrder:       order,
	}

	if err := database.DB.Create(service).Error; err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"id":                   service.ID,
		"name":                 service.Name,
		"description":          service.Description,
		"deutsch_service_name": service.DeutschServiceName,
		"deutsch_description":  service.DeutschDescription,
		"base_price":           service.BasePrice,
		"icon_url":             service.IconURL,
		"category":             service.Category,
		"is_active":            service.IsActive,
		"is_deleted":           false,
		"display_order":        service.DisplayOrder,
		"extras_count":         0,
		"created_at":           service.CreatedAt,
		"updated_at":           service.UpdatedAt,
	}, nil
}

func UpdateAdminService(serviceID string, req ServiceUpdateParams) (map[string]interface{}, error) {
	sid, err := uuid.Parse(serviceID)
	if err != nil {
		return nil, errors.New("invalid service id")
	}

	var service models.Service
	if err := database.DB.First(&service, "id = ?", sid).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("service not found")
		}
		return nil, err
	}

	updates := map[string]interface{}{}
	if req.Name != nil {
		var existing models.Service
		if err := database.DB.Unscoped().Where("name = ? AND id != ?", *req.Name, sid).First(&existing).Error; err == nil {
			return nil, errors.New("service name already exists")
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		updates["name"] = *req.Name
	}
	if req.Description != nil {
		updates["description"] = req.Description
	}
	if req.DeutschName != nil {
		updates["deutsch_service_name"] = req.DeutschName
	}
	if req.DeutschDesc != nil {
		updates["deutsch_description"] = req.DeutschDesc
	}
	if req.BasePrice != nil {
		updates["base_price"] = *req.BasePrice
		// Changing base_price here affects only future bookings; existing booking_extra/base_price snapshots are preserved.
	}
	if req.IconURL != nil {
		updates["icon_url"] = req.IconURL
	}
	if req.Category != nil {
		updates["category"] = req.Category
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}
	if req.DisplayOrder != nil {
		updates["display_order"] = *req.DisplayOrder
	}

	if len(updates) == 0 {
		return map[string]interface{}{
			"id":                   service.ID,
			"name":                 service.Name,
			"description":          service.Description,
			"deutsch_service_name": service.DeutschServiceName,
			"deutsch_description":  service.DeutschDescription,
			"base_price":           service.BasePrice,
			"icon_url":             service.IconURL,
			"category":             service.Category,
			"is_active":            service.IsActive,
			"is_deleted":           service.DeletedAt.Valid,
			"display_order":        service.DisplayOrder,
			"created_at":           service.CreatedAt,
			"updated_at":           service.UpdatedAt,
		}, nil
	}

	if err := database.DB.Model(&service).Updates(updates).Error; err != nil {
		return nil, err
	}

	// Reload so response reflects DB state after update (e.g. updated_at).
	if err := database.DB.First(&service, "id = ?", sid).Error; err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"id":            service.ID,
		"name":          service.Name,
		"description":   service.Description,
		"base_price":    service.BasePrice,
		"icon_url":      service.IconURL,
		"category":      service.Category,
		"is_active":     service.IsActive,
		"is_deleted":    service.DeletedAt.Valid,
		"display_order": service.DisplayOrder,
		"created_at":    service.CreatedAt,
		"updated_at":    service.UpdatedAt,
	}, nil
}

func DeleteAdminService(serviceID string, reason *string) (map[string]interface{}, error) {
	sid, err := uuid.Parse(serviceID)
	if err != nil {
		return nil, errors.New("invalid service id")
	}

	var service models.Service
	if err := database.DB.First(&service, "id = ?", sid).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("service not found")
		}
		return nil, err
	}

	var cleanerCount int64
	if err := database.DB.Model(&models.CleanerService{}).
		Where("service_id = ? AND is_active = ?", sid, true).
		Count(&cleanerCount).Error; err != nil {
		return nil, err
	}

	var bookingCount int64
	if err := database.DB.Model(&models.Booking{}).
		Where("service_id = ? AND status IN ?", sid, []string{"assigned", "accepted", "in_progress", "on_the_way", "awaiting_payment"}).
		Count(&bookingCount).Error; err != nil {
		return nil, err
	}

	if err := database.DB.Delete(&service).Error; err != nil {
		return nil, err
	}

	warnings := make([]string, 0)
	if cleanerCount > 0 {
		warnings = append(warnings, fmt.Sprintf("%d cleaners currently offer this service", cleanerCount))
	}
	if bookingCount > 0 {
		warnings = append(warnings, fmt.Sprintf("%d active bookings reference this service", bookingCount))
	}

	result := map[string]interface{}{
		"id":         service.ID,
		"deleted_at": service.DeletedAt.Time,
	}
	if len(warnings) > 0 {
		result["warnings"] = warnings
	}

	// Reason is captured in code comments only, because there is no dedicated admin audit log table yet.
	_ = reason

	return result, nil
}

func ListAdminExtras(search, serviceID string, includeDeleted bool, page, limit int) ([]map[string]interface{}, map[string]interface{}, error) {
	if page < 1 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	query := database.DB.Table("service_extras").Select(
		"service_extras.id, service_extras.service_id, services.name as service_name, service_extras.name, service_extras.deutsch_extra_name, service_extras.description, service_extras.price, service_extras.is_active, service_extras.display_order, service_extras.created_at, service_extras.updated_at, service_extras.deleted_at",
	).Joins("LEFT JOIN services ON services.id = service_extras.service_id")

	if includeDeleted {
		query = query.Unscoped()
	}
	if search != "" {
		query = query.Where("LOWER(service_extras.name) LIKE ?", "%"+strings.ToLower(search)+"%")
	}
	if serviceID != "" {
		sid, err := uuid.Parse(serviceID)
		if err != nil {
			return nil, nil, errors.New("invalid service id")
		}
		query = query.Where("service_extras.service_id = ?", sid)
	}
	if !includeDeleted {
		query = query.Where("service_extras.deleted_at IS NULL")
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, nil, err
	}

	var rows []adminExtraListRow
	if err := query.Order("service_extras.display_order asc, service_extras.created_at desc").Offset((page - 1) * limit).Limit(limit).Scan(&rows).Error; err != nil {
		return nil, nil, err
	}

	items := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		items = append(items, map[string]interface{}{
			"id":                 row.ID,
			"service_id":         row.ServiceID,
			"service_name":       row.ServiceName,
			"name":               row.Name,
			"deutsch_extra_name": row.DeutschName,
			"description":        row.Description,
			"price":              row.Price,
			"is_active":          row.IsActive,
			"is_deleted":         row.DeletedAt.Valid,
			"display_order":      row.DisplayOrder,
			"created_at":         row.CreatedAt,
			"updated_at":         row.UpdatedAt,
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

func CreateAdminExtra(serviceID, name string, description *string, price int64, displayOrder *int, deutschName *string) (map[string]interface{}, error) {
	sid, err := uuid.Parse(serviceID)
	if err != nil {
		return nil, errors.New("invalid service id")
	}

	var service models.Service
	if err := database.DB.First(&service, "id = ? AND deleted_at IS NULL", sid).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("service not found")
		}
		return nil, err
	}

	order := 0
	if displayOrder != nil {
		order = *displayOrder
	} else {
		if err := database.DB.Model(&models.ServiceExtra{}).
			Where("service_id = ? AND deleted_at IS NULL", sid).
			Select("COALESCE(MAX(display_order), 0)").
			Scan(&order).Error; err != nil {
			return nil, err
		}
		order++
	}

	extra := &models.ServiceExtra{
		ServiceID:        sid,
		Name:             name,
		DeutschExtraName: deutschName,
		Description:      description,
		Price:            price,
		DisplayOrder:     order,
		IsActive:         true,
	}

	if err := database.DB.Create(extra).Error; err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"id":                 extra.ID,
		"service_id":         extra.ServiceID,
		"service_name":       service.Name,
		"name":               extra.Name,
		"deutsch_extra_name": extra.DeutschExtraName,
		"description":        extra.Description,
		"price":              extra.Price,
		"is_active":          extra.IsActive,
		"is_deleted":         false,
		"display_order":      extra.DisplayOrder,
		"created_at":         extra.CreatedAt,
		"updated_at":         extra.UpdatedAt,
	}, nil
}

func UpdateAdminExtra(extraID string, req ExtraUpdateParams) (map[string]interface{}, error) {
	eid, err := uuid.Parse(extraID)
	if err != nil {
		return nil, errors.New("invalid extra id")
	}

	var extra models.ServiceExtra
	if err := database.DB.First(&extra, "id = ?", eid).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("extra not found")
		}
		return nil, err
	}

	updates := map[string]interface{}{}
	if req.Name != nil {
		updates["name"] = *req.Name
	}
	if req.Description != nil {
		updates["description"] = req.Description
	}
	if req.Price != nil {
		updates["price"] = *req.Price
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}
	if req.DisplayOrder != nil {
		updates["display_order"] = *req.DisplayOrder
	}
	if req.DeutschName != nil {
		updates["deutsch_extra_name"] = req.DeutschName
	}

	if len(updates) > 0 {
		if err := database.DB.Model(&extra).Updates(updates).Error; err != nil {
			return nil, err
		}
		if err := database.DB.First(&extra, "id = ?", eid).Error; err != nil {
			return nil, err
		}
	}

	var service models.Service
	_ = database.DB.Select("name").First(&service, "id = ?", extra.ServiceID).Error

	return map[string]interface{}{
		"id":                 extra.ID,
		"service_id":         extra.ServiceID,
		"service_name":       service.Name,
		"name":               extra.Name,
		"deutsch_extra_name": extra.DeutschExtraName,
		"description":        extra.Description,
		"price":              extra.Price,
		"is_active":          extra.IsActive,
		"is_deleted":         extra.DeletedAt.Valid,
		"display_order":      extra.DisplayOrder,
		"created_at":         extra.CreatedAt,
		"updated_at":         extra.UpdatedAt,
	}, nil
}

func DeleteAdminExtra(extraID string, reason *string) (map[string]interface{}, error) {
	eid, err := uuid.Parse(extraID)
	if err != nil {
		return nil, errors.New("invalid extra id")
	}

	var extra models.ServiceExtra
	if err := database.DB.First(&extra, "id = ?", eid).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("extra not found")
		}
		return nil, err
	}

	var bookingCount int64
	if err := database.DB.Model(&models.BookingExtra{}).
		Joins("JOIN bookings ON bookings.id = booking_extras.booking_id").
		Where("booking_extras.service_extra_id = ? AND bookings.status IN ?", eid, []string{"assigned", "accepted", "in_progress", "on_the_way", "awaiting_payment"}).
		Count(&bookingCount).Error; err != nil {
		return nil, err
	}

	if err := database.DB.Delete(&extra).Error; err != nil {
		return nil, err
	}

	result := map[string]interface{}{
		"id":         extra.ID,
		"deleted_at": extra.DeletedAt.Time,
	}
	if bookingCount > 0 {
		result["warnings"] = []string{fmt.Sprintf("%d active bookings reference this extra", bookingCount)}
	}

	_ = reason
	return result, nil
}
