package services

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type IncompleteOnboardingError struct {
	Missing []string
}

func (i IncompleteOnboardingError) Error() string { return "incomplete onboarding" }

// UpdateCleanerPersonalDetails updates user's full name and cleaner profile bio/photo.
func UpdateCleanerPersonalDetails(userID uuid.UUID, fullName string, bio *string, profilePhotoURL *string) error {
	// update user
	if err := database.DB.Model(&models.User{}).Where("id = ?", userID).Update("full_name", fullName).Error; err != nil {
		return err
	}

	// ensure cleaner_profile exists
	var profile models.CleanerProfile
	if err := database.DB.Where("user_id = ?", userID).First(&profile).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			profile = models.CleanerProfile{UserID: userID, Status: string(models.RoleCleaner)}
			profile.Status = "draft"
			if bio != nil {
				profile.Bio = bio
			}
			if profilePhotoURL != nil {
				profile.ProfilePhotoURL = profilePhotoURL
			}
			return database.DB.Create(&profile).Error
		}
		return err
	}

	updates := map[string]interface{}{}
	if bio != nil {
		updates["bio"] = bio
	}
	if profilePhotoURL != nil {
		updates["profile_photo_url"] = profilePhotoURL
	}
	if len(updates) > 0 {
		if err := database.DB.Model(&profile).Updates(updates).Error; err != nil {
			return err
		}
	}
	return nil
}

// UpdateCleanerContactAddress sets base lat/lng and a human-readable address line on cleaner_profile.
// Note: this intentionally does NOT create a row in the shared addresses table; cleaner base location
// is stored directly on cleaner_profile for the matching engine.
func UpdateCleanerContactAddress(userID uuid.UUID, req dto.CleanerContactAddressRequest) error {
	var profile models.CleanerProfile
	if err := database.DB.Where("user_id = ?", userID).First(&profile).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			profile = models.CleanerProfile{UserID: userID, Status: "draft"}
			if err := database.DB.Create(&profile).Error; err != nil {
				return err
			}
		} else {
			return err
		}
	}

	addrLine := req.AddressLine1
	if req.AddressLine2 != "" {
		addrLine = fmt.Sprintf("%s, %s", addrLine, req.AddressLine2)
	}
	addrLine = fmt.Sprintf("%s, %s, %s %s", addrLine, req.City, req.State, req.PostalCode)

	updates := map[string]interface{}{"base_lat": req.Lat, "base_lng": req.Lng, "base_address_line": addrLine}
	if err := database.DB.Model(&profile).Updates(updates).Error; err != nil {
		return err
	}
	return nil
}

// UpdateCleanerServices replaces existing cleaner_service rows and updates work radius.
func UpdateCleanerServices(userID uuid.UUID, req dto.CleanerServicesRequest) error {
	// validate services
	ids := make([]uuid.UUID, 0, len(req.ServiceIDs))
	for _, s := range req.ServiceIDs {
		id, err := uuid.Parse(s)
		if err != nil {
			return fmt.Errorf("invalid service id: %s", s)
		}
		var svc models.Service
		if err := database.DB.Where("id = ? AND is_active = ?", id, true).First(&svc).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return fmt.Errorf("service not found: %s", s)
			}
			return err
		}
		ids = append(ids, id)
	}

	return database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("cleaner_id = ?", userID).Delete(&models.CleanerService{}).Error; err != nil {
			return err
		}
		for _, id := range ids {
			cs := models.CleanerService{CleanerID: userID, ServiceID: id}
			if err := tx.Create(&cs).Error; err != nil {
				return err
			}
		}
		if err := tx.Model(&models.CleanerProfile{}).Where("user_id = ?", userID).Update("work_radius_km", req.WorkRadiusKM).Error; err != nil {
			return err
		}
		return nil
	})
}

// UpdateCleanerAvailability replaces availability rows after validation.
func UpdateCleanerAvailability(userID uuid.UUID, req dto.CleanerAvailabilityRequest) error {
	// validate slots and detect overlaps
	// group by day
	dayMap := map[int][]dto.AvailabilitySlot{}
	for _, s := range req.Slots {
		if s.DayOfWeek < 0 || s.DayOfWeek > 6 {
			return fmt.Errorf("invalid day_of_week: %d", s.DayOfWeek)
		}
		// parse times
		st, err := time.Parse("15:04", s.StartTime)
		if err != nil {
			return fmt.Errorf("invalid start_time: %s", s.StartTime)
		}
		et, err := time.Parse("15:04", s.EndTime)
		if err != nil {
			return fmt.Errorf("invalid end_time: %s", s.EndTime)
		}
		if !st.Before(et) {
			return fmt.Errorf("start_time must be before end_time for day %d", s.DayOfWeek)
		}
		dayMap[s.DayOfWeek] = append(dayMap[s.DayOfWeek], s)
	}

	// check overlaps per day
	for day, slots := range dayMap {
		// sort by start
		sort.Slice(slots, func(i, j int) bool { return slots[i].StartTime < slots[j].StartTime })
		var lastEnd string
		for _, s := range slots {
			if lastEnd != "" && s.StartTime < lastEnd {
				return fmt.Errorf("overlapping slots for day %d", day)
			}
			lastEnd = s.EndTime
		}
	}

	return database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("cleaner_id = ?", userID).Delete(&models.CleanerAvailability{}).Error; err != nil {
			return err
		}
		for _, s := range req.Slots {
			ca := models.CleanerAvailability{CleanerID: userID, DayOfWeek: s.DayOfWeek, StartTime: s.StartTime, EndTime: s.EndTime}
			if err := tx.Create(&ca).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// UpsertCleanerBankDetail creates or updates bank detail; updating resets is_verified to false.
func UpsertCleanerBankDetail(userID uuid.UUID, req dto.CleanerBankDetailsRequest) error {
	var bd models.BankDetail
	if err := database.DB.Where("cleaner_id = ?", userID).First(&bd).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			bd = models.BankDetail{CleanerID: userID, BankName: req.BankName, AccountName: req.AccountName, AccountNumber: req.AccountNumber, BankCode: req.BankCode}
			return database.DB.Create(&bd).Error
		}
		return err
	}
	// update and reset verification
	updates := map[string]interface{}{"bank_name": req.BankName, "account_name": req.AccountName, "account_number": req.AccountNumber, "bank_code": req.BankCode, "is_verified": false}
	return database.DB.Model(&bd).Updates(updates).Error
}

// UploadCleanerDocument uploads a document to Cloudinary (falling back to local
// storage if Cloudinary isn't configured), then upserts the cleaner_documents
// row. If a document of this type already exists and was stored on
// Cloudinary, the old asset is deleted after the new one is successfully
// saved, so a failed re-upload never destroys the previous valid document.
func UploadCleanerDocument(userID uuid.UUID, docType, localFilePath, originalName string, size int64, mimeType string) (*models.CleanerDocument, error) {
	if !dto.ValidCleanerDocumentTypes[docType] {
		return nil, fmt.Errorf("invalid document_type: %s", docType)
	}

	settings, _ := GetPlatformSettings()
	folder := fmt.Sprintf("cleaner-documents/%s", userID.String())

	publicURL, publicID, storageProvider, err := utils.UploadMedia(localFilePath, originalName, folder, settings)
	if err != nil {
		return nil, fmt.Errorf("failed to upload document: %w", err)
	}

	// Clean up the local temp file once it's safely stored remotely.
	if storageProvider == "cloudinary" {
		_ = utils.DeleteUploadedFile(localFilePath)
	}

	var doc models.CleanerDocument
	var previousPublicID *string
	var previousProvider string

	err = database.DB.Where("cleaner_id = ? AND document_type = ?", userID, docType).First(&doc).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			doc = models.CleanerDocument{
				CleanerID:        userID,
				DocumentType:     docType,
				FileURL:          publicURL,
				OriginalFilename: originalName,
				FileSizeBytes:    size,
				MIMEType:         mimeType,
				StorageProvider:  storageProvider,
				Status:           "pending",
				UploadedAt:       time.Now(),
			}
			if publicID != "" {
				doc.PublicID = &publicID
			}
			if createErr := database.DB.Create(&doc).Error; createErr != nil {
				return nil, createErr
			}
			return &doc, nil
		}
		return nil, err
	}

	// Existing row: remember old asset for cleanup, then replace.
	previousPublicID = doc.PublicID
	previousProvider = doc.StorageProvider

	updates := map[string]interface{}{
		"file_url":          publicURL,
		"original_filename": originalName,
		"file_size_bytes":   size,
		"mime_type":         mimeType,
		"storage_provider":  storageProvider,
		"status":            "pending",
		"rejection_reason":  nil,
		"uploaded_at":       time.Now(),
	}
	if publicID != "" {
		updates["public_id"] = publicID
	} else {
		updates["public_id"] = nil
	}
	if updateErr := database.DB.Model(&doc).Updates(updates).Error; updateErr != nil {
		return nil, updateErr
	}

	// Best-effort cleanup of the previous Cloudinary asset — never fails the request.
	if previousProvider == "cloudinary" && previousPublicID != nil && *previousPublicID != "" {
		go func(pid string) {
			_ = utils.DeleteCloudinaryAsset(pid, settings)
		}(*previousPublicID)
	}

	// Refresh and return the current state.
	if err := database.DB.Where("cleaner_id = ? AND document_type = ?", userID, docType).First(&doc).Error; err != nil {
		return nil, err
	}
	return &doc, nil
}

// GetCleanerDocuments returns every uploaded document for a cleaner, keyed by
// document_type, for the onboarding documents screen to render current state.
func GetCleanerDocuments(userID uuid.UUID) (map[string]*models.CleanerDocument, error) {
	var rows []models.CleanerDocument
	if err := database.DB.Where("cleaner_id = ?", userID).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := map[string]*models.CleanerDocument{}
	for i := range rows {
		out[rows[i].DocumentType] = &rows[i]
	}
	return out, nil
}

// CheckOnboardingCompleteness checks required onboarding steps and returns missing steps.
func CheckOnboardingCompleteness(cleanerID string, db *gorm.DB) (bool, []string) {
	missing := []string{}
	cid, err := uuid.Parse(cleanerID)
	if err != nil {
		return false, []string{"invalid_cleaner_id"}
	}

	var profile models.CleanerProfile
	if err := db.Where("user_id = ?", cid).First(&profile).Error; err != nil {
		missing = append(missing, "personal_details")
	} else {
		if profile.ProfilePhotoURL == nil || profile.Bio == nil || *profile.ProfilePhotoURL == "" || (profile.Bio != nil && *profile.Bio == "") {
			missing = append(missing, "personal_details")
		}
		if profile.BaseLat == 0 || profile.BaseLng == 0 {
			missing = append(missing, "contact_address")
		}
	}

	var cnt int64
	db.Model(&models.CleanerService{}).Where("cleaner_id = ?", cid).Count(&cnt)
	if cnt == 0 {
		missing = append(missing, "services")
	}

	db.Model(&models.CleanerAvailability{}).Where("cleaner_id = ?", cid).Count(&cnt)
	if cnt == 0 {
		missing = append(missing, "availability")
	}

	db.Model(&models.BankDetail{}).Where("cleaner_id = ?", cid).Count(&cnt)
	if cnt == 0 {
		missing = append(missing, "bank_details")
	}

	// documents: require all four and not rejected
	docs := map[string]string{}
	rows := []models.CleanerDocument{}
	db.Where("cleaner_id = ?", cid).Find(&rows)
	for _, d := range rows {
		docs[d.DocumentType] = d.Status
	}
	required := []string{"national_id", "proof_of_address", "insurance", "background_check"}
	for _, t := range required {
		st, ok := docs[t]
		if !ok {
			missing = append(missing, "documents")
			break
		}
		if st == "rejected" {
			missing = append(missing, "documents")
			break
		}
	}

	return len(missing) == 0, missing
}

// SubmitCleanerForReview validates completeness and changes status to under_review.
func cleanerProfileStatusAllowsSubmission(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "", "draft", "pending_review", "documents_incomplete":
		return true
	default:
		return false
	}
}

func SubmitCleanerForReview(userID uuid.UUID) error {
	complete, missing := CheckOnboardingCompleteness(userID.String(), database.DB)
	if !complete {
		return IncompleteOnboardingError{Missing: missing}
	}

	var profile models.CleanerProfile
	if err := database.DB.Where("user_id = ?", userID).First(&profile).Error; err != nil {
		return fmt.Errorf("profile not found")
	}
	if profile.Status == "under_review" || profile.Status == "approved" {
		return fmt.Errorf("already submitted or approved")
	}
	if profile.Status == "rejected" {
		return fmt.Errorf("cannot resubmit - contact support")
	}
	if !cleanerProfileStatusAllowsSubmission(profile.Status) {
		return fmt.Errorf("profile status %q does not allow submission", profile.Status)
	}

	return database.DB.Model(&profile).Update("status", "under_review").Error
}

// GetCleanerOnboardingStatus returns structured status data for the cleaner onboarding UI.
func GetCleanerOnboardingStatus(userID uuid.UUID) (map[string]interface{}, error) {
	cid := userID
	var profile models.CleanerProfile
	_ = database.DB.Where("user_id = ?", cid).First(&profile)

	steps := map[string]interface{}{}
	// personal details
	stepsPersonal := false
	if profile.ProfilePhotoURL != nil && profile.Bio != nil && *profile.ProfilePhotoURL != "" && *profile.Bio != "" {
		stepsPersonal = true
	}
	steps["personal_details"] = stepsPersonal

	// contact address
	steps["contact_address"] = (profile.BaseLat != 0 && profile.BaseLng != 0)

	var cnt int64
	database.DB.Model(&models.CleanerService{}).Where("cleaner_id = ?", cid).Count(&cnt)
	steps["services"] = (cnt > 0)

	database.DB.Model(&models.CleanerAvailability{}).Where("cleaner_id = ?", cid).Count(&cnt)
	steps["availability"] = (cnt > 0)

	database.DB.Model(&models.BankDetail{}).Where("cleaner_id = ?", cid).Count(&cnt)
	steps["bank_details"] = (cnt > 0)

	// documents per-type
	docsStatus := map[string]interface{}{"national_id": nil, "proof_of_address": nil, "insurance": nil, "background_check": nil}
	var docs []models.CleanerDocument
	database.DB.Where("cleaner_id = ?", cid).Find(&docs)
	for _, d := range docs {
		docsStatus[d.DocumentType] = map[string]interface{}{
			"status":            d.Status,
			"file_url":          d.FileURL,
			"original_filename": d.OriginalFilename,
			"rejection_reason":  d.RejectionReason,
			"uploaded_at":       d.UploadedAt,
		}
	}
	steps["documents"] = docsStatus

	// can_submit
	complete, _ := CheckOnboardingCompleteness(userID.String(), database.DB)
	canSubmit := complete && cleanerProfileStatusAllowsSubmission(profile.Status)

	return map[string]interface{}{
		"status":           profile.Status,
		"rejection_reason": profile.RejectionReason,
		"steps":            steps,
		"can_submit":       canSubmit,
	}, nil
}
