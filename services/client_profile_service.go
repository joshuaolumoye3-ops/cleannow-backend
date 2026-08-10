package services

import (
	"fmt"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// GetClientProfile returns merged user and client_profile data for a client.
func GetClientProfile(userID uuid.UUID) (*dto.GetProfileResponse, error) {
	var user models.User
	if err := database.DB.First(&user, "id = ?", userID).Error; err != nil {
		return nil, fmt.Errorf("user not found: %w", err)
	}

	var profile models.ClientProfile
	profileErr := database.DB.Where("user_id = ?", userID).First(&profile).Error
	profileExists := profileErr == nil
	if profileErr != nil {
		if profileErr == gorm.ErrRecordNotFound {
			profile = models.ClientProfile{UserID: userID}
			if err := database.DB.Create(&profile).Error; err != nil {
				return nil, fmt.Errorf("creating client profile: %w", err)
			}
			profileExists = true
		} else {
			return nil, fmt.Errorf("fetching client profile: %w", profileErr)
		}
	}

	var bookingTotals struct {
		TotalBookings int64
		TotalSpent    int64
	}
	if err := database.DB.Table("bookings").
		Select("COUNT(*) as total_bookings, COALESCE(SUM(total_price),0) as total_spent").
		Where("client_id = ? AND status IN ?", userID, []string{string(dto.BookingStatusCompleted), string(dto.BookingStatusReviewed)}).
		Scan(&bookingTotals).Error; err != nil {
		return nil, fmt.Errorf("fetching client booking totals: %w", err)
	}

	totalSpent := profile.TotalSpent
	if totalSpent <= 0 {
		totalSpent = bookingTotals.TotalSpent
	}

	var averageRating float64
	if err := database.DB.Table("reviews").
		Select("COALESCE(AVG(rating),0)").
		Where("client_id = ?", userID).
		Scan(&averageRating).Error; err != nil {
		return nil, fmt.Errorf("fetching client average rating: %w", err)
	}

	var totalReviewsGiven int64
	if err := database.DB.Table("reviews").
		Where("client_id = ?", userID).
		Count(&totalReviewsGiven).Error; err != nil {
		return nil, fmt.Errorf("fetching client review count: %w", err)
	}

	resp := &dto.GetProfileResponse{
		ID:             user.ID.String(),
		Email:          user.Email,
		FullName:       user.FullName,
		Phone:          user.Phone,
		EmailVerified:  user.EmailVerified,
		OnboardingStep: profile.OnboardingStep,
		CreatedAt:      user.CreatedAt,
		UpdatedAt:      user.UpdatedAt,
		TotalBookings:  bookingTotals.TotalBookings,
		TotalSpent:     totalSpent,
		AverageRating:  averageRating,
		TotalReviewsGiven: totalReviewsGiven,
		ProfileSet:     profileExists && profile.PropertyType != "",
	}

	resp.ProfilePhotoURL = profile.ProfilePhotoURL
	if profileExists {
		resp.PropertyType = profile.PropertyType
		resp.Bedrooms = profile.Bedrooms
		resp.Bathrooms = profile.Bathrooms
		resp.SizeSQM = profile.SizeSQM
		resp.Notes = profile.Notes
	}

	return resp, nil
}

// UpdateClientProfile updates both user and client_profile fields based on non-nil request fields.
func UpdateClientProfile(userID uuid.UUID, req dto.UpdateProfileRequest) (*dto.GetProfileResponse, error) {
	if req.FullName != nil || req.Phone != nil {
		updates := map[string]interface{}{}
		if req.FullName != nil {
			updates["full_name"] = *req.FullName
		}
		if req.Phone != nil {
			updates["phone"] = *req.Phone
		}
		if err := database.DB.Model(&models.User{}).Where("id = ?", userID).Updates(updates).Error; err != nil {
			return nil, fmt.Errorf("updating user: %w", err)
		}
	}

	profile, err := upsertClientProfile(userID)
	if err != nil {
		return nil, err
	}

	updates := map[string]interface{}{}
	if req.ProfilePhotoURL != nil {
		updates["profile_photo_url"] = *req.ProfilePhotoURL
	}
	if req.PropertyType != nil {
		updates["property_type"] = *req.PropertyType
	}
	if req.Bedrooms != nil {
		updates["bedrooms"] = *req.Bedrooms
	}
	if req.Bathrooms != nil {
		updates["bathrooms"] = *req.Bathrooms
	}
	if req.SizeSQM != nil {
		updates["size_sqm"] = *req.SizeSQM
	}
	if req.Notes != nil {
		updates["notes"] = *req.Notes
	}

	if len(updates) > 0 {
		if err := database.DB.Model(profile).Updates(updates).Error; err != nil {
			return nil, fmt.Errorf("updating client profile: %w", err)
		}
	}

	return GetClientProfile(userID)
}
