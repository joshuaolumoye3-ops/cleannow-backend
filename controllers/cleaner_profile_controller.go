package controllers

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/cleaners/cleannow-backend/models"
	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// GET /api/v1/cleaner/profile
func GetOwnCleanerProfile(c *gin.Context) {
	uid, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}

	out, err := services.GetOwnProfile(uid)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}
	utils.Success(c, http.StatusOK, "profile retrieved", out)
}

// PUT /api/v1/cleaner/profile (multipart/form-data)
func UpdateCleanerProfile(c *gin.Context) {
	uid, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}

	// Allowed fields: full_name, bio, profile_photo (file), work_radius_km
	var fullName *string
	if v := c.PostForm("full_name"); v != "" {
		fullName = &v
	}
	var bio *string
	if v := c.PostForm("bio"); v != "" {
		bio = &v
	}
	var phone *string
	if v := c.PostForm("phone"); v != "" {
		phone = &v
	}
	var workRadius *float64
	if v := c.PostForm("work_radius_km"); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			utils.BadRequest(c, "invalid work_radius_km", nil)
			return
		}
		workRadius = &f
	}

	// Reject protected fields if present
	if c.PostForm("average_rating") != "" || c.PostForm("total_jobs_completed") != "" || c.PostForm("response_rate") != "" || c.PostForm("status") != "" {
		utils.BadRequest(c, "attempt to modify protected fields", nil)
		return
	}

	// Handle profile photo upload
	var newPath *string
	file, err := c.FormFile("profile_photo")
	if err == nil && file != nil {
		savedPath, originalName, _, _, err := utils.SaveUploadedFile(c, "profile_photo", []string{"image/png", "image/jpeg", "image/webp"}, 5)
		if err != nil {
			utils.BadRequest(c, "invalid profile photo", err.Error())
			return
		}

		settings, _ := services.GetPlatformSettings()
		publicURL, _, storageProvider, err := utils.UploadMedia(savedPath, originalName, "cleaner/profiles", settings)
		if err != nil {
			utils.BadRequest(c, "profile photo upload failed", err.Error())
			return
		}
		if storageProvider == "cloudinary" {
			_ = utils.DeleteUploadedFile(savedPath)
		}

		prof, _ := services.GetOwnProfile(uid)
		if prof != nil {
			if pmap, ok := prof["profile"].(map[string]interface{}); ok {
				if old, ok := pmap["profile_photo_url"].(*string); ok && old != nil && *old != "" {
					if strings.HasPrefix(*old, "/") || strings.HasPrefix(*old, "uploads/") || strings.Contains(*old, "\\") {
						_ = utils.DeleteUploadedFile(*old)
					}
				}
			}
		}
		newPath = &publicURL
	}

	if err := services.UpdateProfile(uid, fullName, bio, newPath, workRadius, phone); err != nil {
		utils.InternalError(c, err.Error())
		return
	}
	utils.Success(c, http.StatusOK, "profile updated", nil)
}

// GET /api/v1/cleaner/profile/public/:id
func GetPublicCleanerProfile(c *gin.Context) {
	idStr := c.Param("id")
	uid, err := uuid.Parse(idStr)
	if err != nil {
		utils.BadRequest(c, "invalid id", nil)
		return
	}

	out, err := services.GetPublicProfile(uid)
	if err != nil {
		utils.NotFound(c, "cleaner not found")
		return
	}
	utils.Success(c, http.StatusOK, "public profile", out)
}

// PUT /api/v1/cleaner/availability
type availabilityAddReq struct {
	DayOfWeek int    `json:"day_of_week" binding:"required,min=0,max=6"`
	StartTime string `json:"start_time" binding:"required"`
	EndTime   string `json:"end_time" binding:"required"`
}

type availabilityUpdateReq struct {
	ID        uuid.UUID `json:"id" binding:"required"`
	StartTime string    `json:"start_time" binding:"required"`
	EndTime   string    `json:"end_time" binding:"required"`
}

type availabilityPayload struct {
	Add    []availabilityAddReq    `json:"add"`
	Update []availabilityUpdateReq `json:"update"`
	Delete []uuid.UUID             `json:"delete"`
}

func UpdateAvailability(c *gin.Context) {
	uid, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}

	var payload availabilityPayload
	if !bindJSON(c, &payload) {
		return
	}

	// convert to model structs
	adds := []models.CleanerAvailability{}
	for _, a := range payload.Add {
		adds = append(adds, models.CleanerAvailability{DayOfWeek: a.DayOfWeek, StartTime: a.StartTime, EndTime: a.EndTime})
	}
	updates := []models.CleanerAvailability{}
	for _, u := range payload.Update {
		updates = append(updates, models.CleanerAvailability{ID: u.ID, StartTime: u.StartTime, EndTime: u.EndTime})
	}

	updated, err := services.ManageAvailability(uid, adds, updates, payload.Delete)
	if err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}
	utils.Success(c, http.StatusOK, "availability updated", updated)
}

// PUT /api/v1/cleaner/services
type servicesPayload struct {
	Add    []uuid.UUID `json:"add"`
	Remove []uuid.UUID `json:"remove"`
}

func UpdateServices(c *gin.Context) {
	uid, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}
	var payload servicesPayload
	if !bindJSON(c, &payload) {
		return
	}

	updated, warnings, err := services.ManageServices(uid, payload.Add, payload.Remove)
	if err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}
	utils.Success(c, http.StatusOK, "services updated", map[string]interface{}{"services": updated, "warnings": warnings})
}

// GET /api/v1/cleaner/reviews
func GetCleanerReviews(c *gin.Context) {
	uid, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}
	pageStr := c.DefaultQuery("page", "1")
	limitStr := c.DefaultQuery("limit", "10")
	page, _ := strconv.Atoi(pageStr)
	limit, _ := strconv.Atoi(limitStr)
	var rating *int
	if r := c.Query("rating"); r != "" {
		v, err := strconv.Atoi(r)
		if err == nil {
			rating = &v
		}
	}

	out, meta, err := services.GetReviewsForCleaner(uid, page, limit, rating)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}
	utils.Success(c, http.StatusOK, "reviews", map[string]interface{}{"data": out, "meta": meta})
}
