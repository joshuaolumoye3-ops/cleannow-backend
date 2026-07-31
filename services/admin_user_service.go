package services

import (
	"errors"
	"strings"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func ListAdminUsers(status, search string, page, limit int) ([]map[string]interface{}, map[string]interface{}, error) {
	if page < 1 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	query := database.DB.Model(&models.User{}).Where("role = ?", models.RoleAdmin)
	if status == "active" {
		query = query.Where("is_active = ?", true)
	} else if status == "suspended" {
		query = query.Where("is_active = ?", false)
	}

	if search != "" {
		pattern := "%" + strings.ToLower(search) + "%"
		query = query.Where("LOWER(full_name) LIKE ? OR LOWER(email) LIKE ?", pattern, pattern)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, nil, err
	}

	var users []models.User
	if err := query.Order("created_at desc").Offset((page - 1) * limit).Limit(limit).Find(&users).Error; err != nil {
		return nil, nil, err
	}

	items := make([]map[string]interface{}, 0, len(users))
	for _, user := range users {
		items = append(items, map[string]interface{}{
			"id":             user.ID,
			"email":          user.Email,
			"full_name":      user.FullName,
			"phone":          user.Phone,
			"is_active":      user.IsActive,
			"created_at":     user.CreatedAt,
			"updated_at":     user.UpdatedAt,
			"email_verified": user.EmailVerified,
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

func GetAdminUserDetail(adminID string) (map[string]interface{}, error) {
	id, err := uuid.Parse(adminID)
	if err != nil {
		return nil, err
	}

	var user models.User
	if err := database.DB.Where("id = ? AND role = ?", id, models.RoleAdmin).First(&user).Error; err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"id":             user.ID,
		"email":          user.Email,
		"full_name":      user.FullName,
		"phone":          user.Phone,
		"is_active":      user.IsActive,
		"email_verified": user.EmailVerified,
		"created_at":     user.CreatedAt,
		"updated_at":     user.UpdatedAt,
	}, nil
}

func CreateAdminUser(email, fullName, password string, isActive bool) (*models.User, error) {
	normalizedEmail := strings.TrimSpace(strings.ToLower(email))
	if normalizedEmail == "" {
		return nil, errors.New("email is required")
	}
	if fullName == "" {
		return nil, errors.New("full name is required")
	}
	if password == "" {
		return nil, errors.New("password is required")
	}

	var existing models.User
	if err := database.DB.Where("LOWER(email) = ?", normalizedEmail).First(&existing).Error; err == nil {
		return nil, errors.New("email already in use")
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	passwordHash, err := utils.HashPassword(password)
	if err != nil {
		return nil, err
	}

	user := &models.User{
		Email:         normalizedEmail,
		FullName:      fullName,
		PasswordHash:  passwordHash,
		Role:          models.RoleAdmin,
		Provider:      "local",
		EmailVerified: true,
		IsActive:      isActive,
	}

	if err := database.DB.Create(user).Error; err != nil {
		return nil, err
	}

	return user, nil
}

func getActiveAdminCount(excludeID *uuid.UUID) (int64, error) {
	query := database.DB.Model(&models.User{}).Where("role = ? AND is_active = ?", models.RoleAdmin, true)
	if excludeID != nil {
		query = query.Where("id <> ?", *excludeID)
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func UpdateAdminUser(adminID string, email, fullName, password *string, isActive *bool, currentAdminID string) (*models.User, error) {
	id, err := uuid.Parse(adminID)
	if err != nil {
		return nil, err
	}

	var user models.User
	if err := database.DB.Where("id = ? AND role = ?", id, models.RoleAdmin).First(&user).Error; err != nil {
		return nil, err
	}

	updates := map[string]interface{}{}
	if email != nil {
		normalizedEmail := strings.TrimSpace(strings.ToLower(*email))
		if normalizedEmail == "" {
			return nil, errors.New("email is required")
		}
		var existing models.User
		if err := database.DB.Where("LOWER(email) = ? AND id <> ?", normalizedEmail, id).First(&existing).Error; err == nil {
			return nil, errors.New("email already in use")
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		updates["email"] = normalizedEmail
	}
	if fullName != nil {
		if strings.TrimSpace(*fullName) == "" {
			return nil, errors.New("full name is required")
		}
		updates["full_name"] = *fullName
	}
	if password != nil {
		if strings.TrimSpace(*password) == "" {
			return nil, errors.New("password cannot be empty")
		}
		passwordHash, err := utils.HashPassword(*password)
		if err != nil {
			return nil, err
		}
		updates["password_hash"] = passwordHash
	}
	if isActive != nil {
		if !*isActive && adminID == currentAdminID {
			remaining, err := getActiveAdminCount(&id)
			if err != nil {
				return nil, err
			}
			if remaining == 0 {
				return nil, errors.New("cannot deactivate the last active admin user")
			}
		}
		updates["is_active"] = *isActive
	}

	if len(updates) > 0 {
		if err := database.DB.Model(&user).Updates(updates).Error; err != nil {
			return nil, err
		}
	}

	if err := database.DB.First(&user, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func DeleteAdminUser(adminID, currentAdminID string) error {
	if adminID == currentAdminID {
		return errors.New("cannot delete your own admin account")
	}

	id, err := uuid.Parse(adminID)
	if err != nil {
		return err
	}

	remaining, err := getActiveAdminCount(&id)
	if err != nil {
		return err
	}
	if remaining == 0 {
		return errors.New("cannot delete the last active admin user")
	}

	res := database.DB.Where("id = ? AND role = ?", id, models.RoleAdmin).Delete(&models.User{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
