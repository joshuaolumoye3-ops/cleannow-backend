package controllers

import (
	"net/http"
	"strings"

	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
)

func CleanerPersonalDetails(c *gin.Context) {
	// multipart form: full_name, bio, profile_photo
	fullName := c.PostForm("full_name")
	bio := c.PostForm("bio")

	if strings.TrimSpace(fullName) == "" {
		utils.BadRequest(c, "full_name is required", nil)
		return
	}

	// optional file
	var savedPath string
	if _, fhErr := c.FormFile("profile_photo"); fhErr == nil {
		allowed := []string{"image/jpeg", "image/png"}
		path, _, _, _, err := utils.SaveUploadedFile(c, "profile_photo", allowed, 5)
		if err != nil {
			utils.BadRequest(c, err.Error(), nil)
			return
		}
		savedPath = path
	}

	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user")
		return
	}

	// Update full name on users and cleaner profile
	if err := services.UpdateCleanerPersonalDetails(userID, fullName, &bio, &savedPath); err != nil {
		utils.InternalError(c, err.Error())
		return
	}
	utils.Success(c, http.StatusOK, "personal details updated", nil)
}

func CleanerContactAddress(c *gin.Context) {
	var req dto.CleanerContactAddressRequest
	if !bindJSON(c, &req) {
		return
	}
	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user")
		return
	}
	if err := services.UpdateCleanerContactAddress(userID, req); err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}
	utils.Success(c, http.StatusOK, "contact address updated", nil)
}

func CleanerServices(c *gin.Context) {
	var req dto.CleanerServicesRequest
	if !bindJSON(c, &req) {
		return
	}
	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user")
		return
	}
	if err := services.UpdateCleanerServices(userID, req); err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}
	utils.Success(c, http.StatusOK, "services updated", nil)
}

func CleanerAvailability(c *gin.Context) {
	var req dto.CleanerAvailabilityRequest
	if !bindJSON(c, &req) {
		return
	}
	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user")
		return
	}
	if err := services.UpdateCleanerAvailability(userID, req); err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}
	utils.Success(c, http.StatusOK, "availability updated", nil)
}

func CleanerBankDetails(c *gin.Context) {
	var req dto.CleanerBankDetailsRequest
	if !bindJSON(c, &req) {
		return
	}
	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user")
		return
	}
	if err := services.UpsertCleanerBankDetail(userID, req); err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}
	utils.Success(c, http.StatusOK, "bank details saved", nil)
}

// CleanerUploadDocument accepts a single multipart document upload for one
// of the four required document types, stores it via Cloudinary (falling
// back to local disk if Cloudinary isn't configured), and upserts the
// corresponding cleaner_documents row. Max size is enforced here at 10MB —
// keep this in sync with dto.MaxDocumentUploadSizeMB and the frontend's
// pre-upload size check in documents.tsx.
func CleanerUploadDocument(c *gin.Context) {
	docType := strings.TrimSpace(c.PostForm("document_type"))
	if docType == "" {
		utils.BadRequest(c, "document_type is required", nil)
		return
	}
	if !dto.ValidCleanerDocumentTypes[docType] {
		utils.BadRequest(c, "invalid document_type", map[string]interface{}{
			"allowed": []string{"national_id", "proof_of_address", "insurance", "background_check"},
		})
		return
	}

	allowed := []string{"application/pdf", "image/jpeg", "image/png", "image/webp"}
	path, original, size, mimeType, err := utils.SaveUploadedFile(c, "file", allowed, dto.MaxDocumentUploadSizeMB)
	if err != nil {
		// SaveUploadedFile returns a descriptive error for both "too large"
		// and "wrong type" cases — surface it directly so the app can show
		// a precise message instead of a generic failure.
		utils.BadRequest(c, err.Error(), map[string]interface{}{
			"max_size_mb":   dto.MaxDocumentUploadSizeMB,
			"allowed_types": allowed,
		})
		return
	}

	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user")
		return
	}

	doc, err := services.UploadCleanerDocument(userID, docType, path, original, size, mimeType)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	utils.Success(c, http.StatusOK, "document uploaded", gin.H{
		"document_type":     doc.DocumentType,
		"file_url":          doc.FileURL,
		"original_filename": doc.OriginalFilename,
		"status":            doc.Status,
		"uploaded_at":       doc.UploadedAt,
	})
}

// CleanerGetDocuments returns the cleaner's current documents keyed by type,
// so the onboarding documents screen can render already-uploaded state
// (thumbnail/filename/status) instead of starting blank every time.
func CleanerGetDocuments(c *gin.Context) {
	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user")
		return
	}

	docsByType, err := services.GetCleanerDocuments(userID)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}

	required := []string{"national_id", "proof_of_address", "insurance", "background_check"}
	out := gin.H{}
	for _, t := range required {
		if d, ok := docsByType[t]; ok && d != nil {
			out[t] = gin.H{
				"file_url":          d.FileURL,
				"original_filename": d.OriginalFilename,
				"status":            d.Status,
				"rejection_reason":  d.RejectionReason,
				"uploaded_at":       d.UploadedAt,
			}
		} else {
			out[t] = nil
		}
	}

	utils.Success(c, http.StatusOK, "documents fetched", out)
}

func CleanerSubmitForReview(c *gin.Context) {
	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user")
		return
	}
	if err := services.SubmitCleanerForReview(userID); err != nil {
		if incomplete, ok := err.(services.IncompleteOnboardingError); ok {
			utils.BadRequest(c, "incomplete onboarding", map[string]interface{}{"missing": incomplete.Missing})
			return
		}
		utils.BadRequest(c, err.Error(), nil)
		return
	}
	utils.Success(c, http.StatusOK, "submitted for review", nil)
}

func CleanerOnboardingStatus(c *gin.Context) {
	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Unauthorized(c, "invalid user")
		return
	}
	status, err := services.GetCleanerOnboardingStatus(userID)
	if err != nil {
		utils.InternalError(c, err.Error())
		return
	}
	utils.Success(c, http.StatusOK, "status fetched", status)
}
