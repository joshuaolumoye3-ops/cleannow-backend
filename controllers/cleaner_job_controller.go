package controllers

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
)

type availableJobsQuery struct {
	Page          int     `form:"page" binding:"omitempty,min=1"`
	Limit         int     `form:"limit" binding:"omitempty,min=1,max=100"`
	MaxDistanceKm float64 `form:"max_distance_km" binding:"omitempty,min=0"`
	DistanceKm    float64 `form:"distance_km" binding:"omitempty,min=0"`
	RadiusKm      float64 `form:"radius_km" binding:"omitempty,min=0"`
	Today         bool    `form:"today"`
	HighPay       bool    `form:"high_pay"`
	Service       string  `form:"service" binding:"omitempty"`
	Category      string  `form:"category" binding:"omitempty"`
	Keyword       string  `form:"keyword" binding:"omitempty"`
	Lat           float64 `form:"lat" binding:"omitempty,gte=-90,lte=90"`
	Lng           float64 `form:"lng" binding:"omitempty,gte=-180,lte=180"`
}

func GetAvailableJobs(c *gin.Context) {
	cleanerID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}

	var query availableJobsQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		fieldErrs := utils.ValidationErrors(err)
		if len(fieldErrs) > 0 {
			utils.BadRequest(c, "validation failed", fieldErrs)
		} else {
			utils.BadRequest(c, err.Error(), nil)
		}
		return
	}

	jobs, err := services.GetAvailableJobs(cleanerID, services.AvailableJobsQuery{
		Page:          query.Page,
		Limit:         query.Limit,
		MaxDistanceKm: query.MaxDistanceKm,
		DistanceKm:    query.DistanceKm,
		RadiusKm:      query.RadiusKm,
		Today:         query.Today,
		HighPay:       query.HighPay,
		Service:       query.Service,
		Category:      query.Category,
		Keyword:       query.Keyword,
		Lat:           query.Lat,
		Lng:           query.Lng,
	})
	if err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}
	utils.Success(c, http.StatusOK, "available jobs retrieved", jobs)
}

func GetAvailableJobDetail(c *gin.Context) {
	cleanerID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}
	bookingID := c.Param("id")

	job, err := services.GetAvailableJobDetail(bookingID, cleanerID)
	if err != nil {
		utils.Fail(c, http.StatusNotFound, err.Error(), nil)
		return
	}
	utils.Success(c, http.StatusOK, "available job detail retrieved", job)
}

func AcceptJob(c *gin.Context) {
	cleanerID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}
	bookingID := c.Param("id")

	job, err := services.AcceptJob(bookingID, cleanerID)
	if err != nil {
		if err == services.ErrJobUnavailable || err == services.ErrJobTaken {
			utils.Conflict(c, err.Error())
			return
		}
		utils.InternalError(c, err.Error())
		return
	}
	utils.Success(c, http.StatusOK, "job accepted", job)
}

func DeclineJob(c *gin.Context) {
	cleanerID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}
	bookingID := c.Param("id")

	if err := services.DeclineJob(bookingID, cleanerID); err != nil {
		if err == services.ErrJobUnavailable {
			utils.Conflict(c, err.Error())
			return
		}
		utils.InternalError(c, err.Error())
		return
	}
	utils.Success(c, http.StatusOK, "job declined", nil)
}

type jobListQuery struct {
	Tab  string `form:"tab" binding:"omitempty,oneof=upcoming active completed"`
	Page int    `form:"page" binding:"omitempty,min=1"`
}

func GetCleanerJobs(c *gin.Context) {
	cleanerID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}

	var query jobListQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		fieldErrs := utils.ValidationErrors(err)
		if len(fieldErrs) > 0 {
			utils.BadRequest(c, "validation failed", fieldErrs)
		} else {
			utils.BadRequest(c, err.Error(), nil)
		}
		return
	}

	jobs, err := services.ListCleanerJobs(cleanerID, query.Tab, query.Page)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}
	utils.Success(c, http.StatusOK, "cleaner jobs retrieved", jobs)
}

func GetCleanerJobDetail(c *gin.Context) {
	cleanerID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}
	bookingID := c.Param("id")

	job, err := services.GetCleanerJobDetail(bookingID, cleanerID)
	if err != nil {
		utils.Fail(c, http.StatusNotFound, err.Error(), nil)
		return
	}
	utils.Success(c, http.StatusOK, "job detail retrieved", job)
}

// GetCleanerRecurringTimeline returns the full occurrence history/schedule
// for a recurring series the cleaner has worked (or is the preferred
// cleaner for), so they can see completed cleanings, the current one, and
// whether the next one has been funded yet.
func GetCleanerRecurringTimeline(c *gin.Context) {
	cleanerID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}
	seriesID := c.Param("seriesId")

	timeline, err := services.GetCleanerRecurringTimeline(seriesID, cleanerID)
	if err != nil {
		utils.Fail(c, http.StatusNotFound, err.Error(), nil)
		return
	}
	utils.Success(c, http.StatusOK, "recurring timeline retrieved", timeline)
}

type checklistTaskRequest struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Done     bool   `json:"done"`
	Approved bool   `json:"approved"`
}

type checklistSyncRequest struct {
	Tasks []checklistTaskRequest `json:"tasks" binding:"required"`
}

func MarkJobArrived(c *gin.Context) {
	cleanerID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}
	bookingID := c.Param("id")

	// optional body: { "occurrence_id": "..." }
	var payload struct {
		OccurrenceID string `json:"occurrence_id"`
	}
	// bind JSON if present
	if c.Request != nil && c.Request.ContentLength > 0 {
		if !bindJSON(c, &payload) {
			return
		}
	}

	var occPtr *string
	if strings.TrimSpace(payload.OccurrenceID) != "" {
		occPtr = &payload.OccurrenceID
	}

	job, err := services.MarkJobArrived(bookingID, cleanerID, occPtr)
	if err != nil {
		if err == services.ErrInvalidJobState || err == services.ErrTooEarlyToArrive || err == services.ErrAwaitingPayment {
			utils.BadRequest(c, err.Error(), nil)
			return
		}
		utils.Fail(c, http.StatusNotFound, err.Error(), nil)
		return
	}
	utils.Success(c, http.StatusOK, "arrival recorded", job)
}

func SyncJobChecklistProgress(c *gin.Context) {
	cleanerID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}
	bookingID := c.Param("id")

	var req checklistSyncRequest
	if !bindJSON(c, &req) {
		return
	}

	updates := make([]services.ChecklistTaskUpdate, 0, len(req.Tasks))
	for _, task := range req.Tasks {
		updates = append(updates, services.ChecklistTaskUpdate{ID: task.ID, Label: task.Label, Done: task.Done, Approved: task.Approved})
	}

	checklist, err := services.SyncJobChecklistProgress(bookingID, cleanerID, updates)
	if err != nil {
		if err == services.ErrInvalidJobState {
			utils.BadRequest(c, err.Error(), nil)
			return
		}
		utils.InternalError(c, err.Error())
		return
	}
	utils.Success(c, http.StatusOK, "checklist updated", checklist)
}

func ApproveJobChecklistProgress(c *gin.Context) {
	cleanerID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}
	bookingID := c.Param("id")

	checklist, err := services.ApproveJobChecklistProgress(bookingID, cleanerID)
	if err != nil {
		if err == services.ErrInvalidJobState {
			utils.BadRequest(c, err.Error(), nil)
			return
		}
		utils.InternalError(c, err.Error())
		return
	}
	utils.Success(c, http.StatusOK, "checklist approved", checklist)
}

func StartJob(c *gin.Context) {
	cleanerID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}
	bookingID := c.Param("id")

	job, err := services.StartJob(bookingID, cleanerID)
	if err != nil {
		if err == services.ErrInvalidJobState {
			utils.BadRequest(c, err.Error(), nil)
			return
		}
		utils.Fail(c, http.StatusNotFound, err.Error(), nil)
		return
	}
	utils.Success(c, http.StatusOK, "job started", job)
}

func CompleteJob(c *gin.Context) {
	cleanerID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}
	bookingID := c.Param("id")

	// optional checklist payload when marking complete
	var payload struct {
		Tasks []services.ChecklistTaskUpdate `json:"tasks"`
	}
	// bind if body present
	if c.Request != nil && c.Request.ContentLength > 0 {
		if !bindJSON(c, &payload) {
			return
		}
	}

	job, err := services.CompleteJob(bookingID, cleanerID, payload.Tasks)
	if err != nil {
		if err == services.ErrInvalidJobState {
			utils.BadRequest(c, err.Error(), nil)
			return
		}
		utils.Fail(c, http.StatusNotFound, err.Error(), nil)
		return
	}
	utils.Success(c, http.StatusOK, "job completed", job)
}

func UploadJobMedia(c *gin.Context) {
	cleanerID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}
	bookingID := c.Param("id")

	mediaType := strings.TrimSpace(c.PostForm("type"))
	if mediaType == "" {
		mediaType = "job"
	}
	note := strings.TrimSpace(c.PostForm("note"))

	savedPath, originalName, _, _, err := utils.SaveUploadedFile(c, "photo", []string{"image/jpeg", "image/png", "image/webp"}, 10)
	if err != nil {
		utils.BadRequest(c, "invalid media upload", err.Error())
		return
	}

	settings, err := services.GetPlatformSettings()
	if err != nil {
		settings = nil
	}
	folder := fmt.Sprintf("jobs/%s", bookingID)
	publicURL, publicID, storageProvider, err := utils.UploadMedia(savedPath, originalName, folder, settings)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	// Remove local copy once it's safely on Cloudinary (or if it ended up local anyway, leave it as the actual file)
	if storageProvider == "cloudinary" {
		if delErr := utils.DeleteUploadedFile(savedPath); delErr != nil {
			fmt.Printf("warning: failed to delete local file %s after cloudinary upload: %v\n", savedPath, delErr)
		}
	}

	// optional occurrence_id form field: if provided, upload against that occurrence booking
	occID := strings.TrimSpace(c.PostForm("occurrence_id"))
	targetBookingID := bookingID
	if occID != "" {
		targetBookingID = occID
	}

	photo, err := services.UploadJobPhoto(targetBookingID, cleanerID, publicURL, originalName, mediaType, note, storageProvider, publicID)
	if err != nil {
		if err == services.ErrInvalidJobState {
			utils.BadRequest(c, err.Error(), nil)
			return
		}
		utils.InternalError(c, err.Error())
		return
	}
	utils.Success(c, http.StatusOK, "media uploaded", photo)
}

func UploadJobPhoto(c *gin.Context) {
	UploadJobMedia(c)
}

func DeleteJobPhoto(c *gin.Context) {
	cleanerID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}
	bookingID := c.Param("id")
	photoID := c.Param("photoId")

	if err := services.DeleteJobPhoto(bookingID, photoID, cleanerID); err != nil {
		utils.Fail(c, http.StatusNotFound, err.Error(), nil)
		return
	}
	utils.Success(c, http.StatusOK, "photo deleted", nil)
}

type locationPayload struct {
	Lat float64 `json:"lat" binding:"required,gte=-90,lte=90"`
	Lng float64 `json:"lng" binding:"required,gte=-180,lte=180"`
}

func UpsertCleanerLocation(c *gin.Context) {
	cleanerID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "unauthenticated")
		return
	}

	var payload locationPayload
	if !bindJSON(c, &payload) {
		return
	}

	if err := services.UpsertCleanerLocation(cleanerID, payload.Lat, payload.Lng); err != nil {
		utils.InternalError(c, err.Error())
		return
	}
	utils.Success(c, http.StatusOK, "location updated", nil)
}
