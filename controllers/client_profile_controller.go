package controllers

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
)

// GetClientProfile returns the authenticated user's profile (merged user + client_profile data).
func GetClientProfile(c *gin.Context) {
	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	profile, err := services.GetClientProfile(userID)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "profile fetched", profile)
}

// UpdateClientProfile updates the authenticated user's profile with partial updates.
func UpdateClientProfile(c *gin.Context) {
	var req dto.UpdateProfileRequest
	contentType := c.ContentType()
	if strings.HasPrefix(contentType, "multipart/form-data") {
		if v := c.PostForm("full_name"); v != "" {
			req.FullName = &v
		}
		if v := c.PostForm("phone"); v != "" {
			req.Phone = &v
		}
		if v := c.PostForm("profile_photo_url"); v != "" {
			req.ProfilePhotoURL = &v
		}
		if v := c.PostForm("property_type"); v != "" {
			req.PropertyType = &v
		}
		if v := c.PostForm("bedrooms"); v != "" {
			parsed, err := strconv.Atoi(v)
			if err != nil {
				utils.BadRequest(c, "invalid bedrooms", nil)
				return
			}
			req.Bedrooms = &parsed
		}
		if v := c.PostForm("bathrooms"); v != "" {
			parsed, err := strconv.Atoi(v)
			if err != nil {
				utils.BadRequest(c, "invalid bathrooms", nil)
				return
			}
			req.Bathrooms = &parsed
		}
		if v := c.PostForm("size_sqm"); v != "" {
			parsed, err := strconv.ParseFloat(v, 64)
			if err != nil {
				utils.BadRequest(c, "invalid size_sqm", nil)
				return
			}
			req.SizeSQM = &parsed
		}
		if v := c.PostForm("notes"); v != "" {
			req.Notes = &v
		}

		file, err := c.FormFile("profile_photo")
		if err == nil && file != nil {
			savedPath, originalName, _, _, err := utils.SaveUploadedFile(c, "profile_photo", []string{"image/png", "image/jpeg", "image/webp"}, 5)
			if err != nil {
				utils.BadRequest(c, "invalid profile photo", err.Error())
				return
			}

			settings, _ := services.GetPlatformSettings()
			publicURL, _, storageProvider, err := utils.UploadMedia(savedPath, originalName, "client/profiles", settings)
			if err != nil {
				utils.BadRequest(c, "profile photo upload failed", err.Error())
				return
			}
			if storageProvider == "cloudinary" {
				_ = utils.DeleteUploadedFile(savedPath)
			}
			req.ProfilePhotoURL = &publicURL
		}
	} else {
		if !bindJSON(c, &req) {
			return
		}
	}

	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user context")
		return
	}

	profile, err := services.UpdateClientProfile(userID, req)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "profile updated", profile)
}
