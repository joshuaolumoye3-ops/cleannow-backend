package services

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// HasTimeOverlap returns true if newSlot overlaps any existing active slot on the same day.
func HasTimeOverlap(existing []models.CleanerAvailability, newSlot models.CleanerAvailability) bool {
	nsStart := parseTimeToMinutes(newSlot.StartTime)
	nsEnd := parseTimeToMinutes(newSlot.EndTime)
	for _, ex := range existing {
		if !ex.IsActive || ex.DayOfWeek != newSlot.DayOfWeek {
			continue
		}
		exStart := parseTimeToMinutes(ex.StartTime)
		exEnd := parseTimeToMinutes(ex.EndTime)
		// overlap if start < exEnd AND end > exStart
		if nsStart < exEnd && nsEnd > exStart {
			return true
		}
	}
	return false
}

func parseTimeToMinutes(t string) int {
	// t expected "HH:MM"
	parts := strings.Split(t, ":")
	if len(parts) != 2 {
		return 0
	}
	var h, m int
	fmt.Sscanf(parts[0], "%d", &h)
	fmt.Sscanf(parts[1], "%d", &m)
	return h*60 + m
}

func parseCleanerAddressParts(addressLine *string) map[string]interface{} {
	addressParts := map[string]interface{}{
		"address_line1": "",
		"address_line2": "",
		"city":          "",
		"state":         "",
		"postal_code":   "",
	}

	if addressLine == nil || strings.TrimSpace(*addressLine) == "" {
		return addressParts
	}

	parts := strings.Split(*addressLine, ",")
	trimmed := make([]string, 0, len(parts))
	for _, part := range parts {
		p := strings.TrimSpace(part)
		if p != "" {
			trimmed = append(trimmed, p)
		}
	}

	if len(trimmed) == 0 {
		return addressParts
	}

	addressParts["address_line1"] = trimmed[0]
	if len(trimmed) >= 4 {
		addressParts["address_line2"] = strings.Join(trimmed[1:len(trimmed)-2], ", ")
		addressParts["city"] = trimmed[len(trimmed)-2]
		statePostal := trimmed[len(trimmed)-1]
		if idx := strings.LastIndex(statePostal, " "); idx > 0 {
			addressParts["state"] = strings.TrimSpace(statePostal[:idx])
			addressParts["postal_code"] = strings.TrimSpace(statePostal[idx+1:])
		} else {
			addressParts["state"] = statePostal
		}
	} else if len(trimmed) == 3 {
		addressParts["city"] = trimmed[1]
		statePostal := trimmed[2]
		if idx := strings.LastIndex(statePostal, " "); idx > 0 {
			addressParts["state"] = strings.TrimSpace(statePostal[:idx])
			addressParts["postal_code"] = strings.TrimSpace(statePostal[idx+1:])
		} else {
			addressParts["state"] = statePostal
		}
	} else if len(trimmed) == 2 {
		addressParts["city"] = trimmed[1]
	}

	return addressParts
}

// GetOwnProfile returns merged profile data for the cleaner (for their private view).
func GetOwnProfile(cleanerID uuid.UUID) (map[string]interface{}, error) {
	db := database.DB

	// Load User
	var user models.User
	if err := db.First(&user, "id = ?", cleanerID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("user not found")
		}
		return nil, err
	}

	// Load CleanerProfile
	var profile models.CleanerProfile
	if err := db.First(&profile, "user_id = ?", cleanerID).Error; err != nil && err != gorm.ErrRecordNotFound {
		return nil, err
	}

	// These are derived from the source tables so the profile cannot become
	// stale when a booking is completed by a different workflow (for example,
	// client approval or an admin status change).
	totalJobsCompleted, responseRate, err := calculateCleanerMetrics(db, cleanerID)
	if err != nil {
		return nil, err
	}
	profile.TotalJobsCompleted = totalJobsCompleted
	profile.ResponseRate = responseRate
	if profile.ID != uuid.Nil {
		if err := db.Model(&models.CleanerProfile{}).Where("user_id = ?", cleanerID).
			Updates(map[string]interface{}{"total_jobs_completed": totalJobsCompleted, "response_rate": responseRate}).Error; err != nil {
			return nil, err
		}
	}

	// Services offered (join CleanerService -> Service)
	var servicesList []struct {
		ID        uuid.UUID
		Name      string
		BasePrice int64
	}
	if err := db.Table("cleaner_services").Select("services.id, services.name, services.base_price").Joins("left join services on services.id = cleaner_services.service_id").Where("cleaner_services.cleaner_id = ?", cleanerID).Scan(&servicesList).Error; err != nil {
		return nil, err
	}

	// Availability
	var avail []models.CleanerAvailability
	if err := db.Where("cleaner_id = ? AND is_active = ?", cleanerID, true).Order("day_of_week, start_time").Find(&avail).Error; err != nil {
		return nil, err
	}

	// Bank detail (mask account number)
	var bank models.BankDetail
	masked := (*string)(nil)
	if err := db.First(&bank, "cleaner_id = ?", cleanerID).Error; err == nil {
		acc := bank.AccountNumber
		last := ""
		if len(acc) >= 4 {
			last = acc[len(acc)-4:]
		} else {
			last = acc
		}
		m := "****" + last
		masked = &m
	}

	addressParts := parseCleanerAddressParts(profile.BaseAddressLine)

	// Build response
	out := map[string]interface{}{
		"user": map[string]interface{}{
			"full_name":      user.FullName,
			"email":          user.Email,
			"phone":          user.Phone,
			"email_verified": user.EmailVerified,
			"created_at":     user.CreatedAt,
		},
		"profile": map[string]interface{}{
			"bio":                  profile.Bio,
			"profile_photo_url":    profile.ProfilePhotoURL,
			"average_rating":       profile.AverageRating,
			"total_jobs_completed": profile.TotalJobsCompleted,
			"response_rate":        profile.ResponseRate,
			"work_radius_km":       profile.WorkRadiusKM,
			"base_address_line":    profile.BaseAddressLine,
			"base_lat":             profile.BaseLat,
			"base_lng":             profile.BaseLng,
			"status":               profile.Status,
			"rejection_reason":     profile.RejectionReason,
			// onboarding completeness can be derived simply here as a convenience
			"onboarding_complete": profile.Status == "approved",
		},
		"address": map[string]interface{}{
			"lat":           profile.BaseLat,
			"lng":           profile.BaseLng,
			"address_line1": addressParts["address_line1"],
			"address_line2": addressParts["address_line2"],
			"city":          addressParts["city"],
			"state":         addressParts["state"],
			"postal_code":   addressParts["postal_code"],
		},
		"services":     servicesList,
		"availability": avail,
		"bank_detail": map[string]interface{}{
			"bank_name":    bank.BankName,
			"account_name": bank.AccountName,
			"account_mask": masked,
		},
	}

	return out, nil
}

// calculateCleanerMetrics derives cleaner statistics from their authoritative
// records. Response rate means invitations answered before expiry: accepted
// and declined are responses, expired invitations are non-responses, and
// still-pending invitations are not included until they expire. An
// expired_superseded invitation is excluded because the offer was withdrawn
// when another cleaner claimed the booking.
func calculateCleanerMetrics(db *gorm.DB, cleanerID uuid.UUID) (int, float64, error) {
	var completed int64
	if err := db.Model(&models.Booking{}).
		Where("cleaner_id = ? AND status IN ?", cleanerID, []string{"COMPLETED", "REVIEWED"}).
		Count(&completed).Error; err != nil {
		return 0, 0, err
	}

	now := time.Now()
	eligible := db.Model(&models.BookingNotification{}).
		Where("cleaner_id = ? AND (status IN ? OR (status = ? AND expires_at <= ?))",
			cleanerID, []string{"accepted", "declined", "expired"}, "sent", now)
	var eligibleCount int64
	if err := eligible.Count(&eligibleCount).Error; err != nil {
		return 0, 0, err
	}

	var respondedCount int64
	if err := db.Model(&models.BookingNotification{}).
		Where("cleaner_id = ? AND status IN ?", cleanerID, []string{"accepted", "declined"}).
		Count(&respondedCount).Error; err != nil {
		return 0, 0, err
	}

	rate := 0.0
	if eligibleCount > 0 {
		rate = float64(respondedCount) / float64(eligibleCount)
	}
	return int(completed), rate, nil
}

func syncCleanerMetricsTx(tx *gorm.DB, cleanerID uuid.UUID) error {
	completed, responseRate, err := calculateCleanerMetrics(tx, cleanerID)
	if err != nil {
		return err
	}
	return tx.Model(&models.CleanerProfile{}).Where("user_id = ?", cleanerID).
		Updates(map[string]interface{}{"total_jobs_completed": completed, "response_rate": responseRate}).Error
}

// UpdateProfile updates allowed profile fields. fullName and phone update the users table; others update cleaner_profile.
func UpdateProfile(cleanerID uuid.UUID, fullName *string, bio *string, profilePhotoPath *string, workRadiusKM *float64, phone *string) error {
	db := database.DB

	return db.Transaction(func(tx *gorm.DB) error {
		if fullName != nil {
			if err := tx.Model(&models.User{}).Where("id = ?", cleanerID).Update("full_name", *fullName).Error; err != nil {
				return err
			}
		}
		if phone != nil {
			if err := tx.Model(&models.User{}).Where("id = ?", cleanerID).Update("phone", *phone).Error; err != nil {
				return err
			}
		}

		// Upsert cleaner_profile row
		var cp models.CleanerProfile
		if err := tx.First(&cp, "user_id = ?", cleanerID).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				cp = models.CleanerProfile{UserID: cleanerID}
				if profilePhotoPath != nil {
					cp.ProfilePhotoURL = profilePhotoPath
				}
				if bio != nil {
					cp.Bio = bio
				}
				if workRadiusKM != nil {
					cp.WorkRadiusKM = *workRadiusKM
				}
				if err := tx.Create(&cp).Error; err != nil {
					return err
				}
				return nil
			}
			return err
		}

		updates := map[string]interface{}{}
		if profilePhotoPath != nil {
			updates["profile_photo_url"] = *profilePhotoPath
		}
		if bio != nil {
			updates["bio"] = bio
		}
		if workRadiusKM != nil {
			updates["work_radius_km"] = *workRadiusKM
		}
		if len(updates) > 0 {
			if err := tx.Model(&models.CleanerProfile{}).Where("user_id = ?", cleanerID).Updates(updates).Error; err != nil {
				return err
			}
		}

		return nil
	})
}

// ManageAvailability performs add/update/delete operations in a single transaction and returns updated list.
func ManageAvailability(cleanerID uuid.UUID, add []models.CleanerAvailability, update []models.CleanerAvailability, deleteIDs []uuid.UUID) ([]models.CleanerAvailability, error) {
	db := database.DB

	var result []models.CleanerAvailability

	err := db.Transaction(func(tx *gorm.DB) error {
		// load existing active slots for overlap checks
		var existing []models.CleanerAvailability
		if err := tx.Where("cleaner_id = ? AND is_active = ?", cleanerID, true).Find(&existing).Error; err != nil {
			return err
		}

		// Validate add slots
		for _, s := range add {
			s.CleanerID = cleanerID
			if s.DayOfWeek < 0 || s.DayOfWeek > 6 {
				return fmt.Errorf("invalid day_of_week: %d", s.DayOfWeek)
			}
			if parseTimeToMinutes(s.StartTime) >= parseTimeToMinutes(s.EndTime) {
				return fmt.Errorf("start_time must be before end_time")
			}
			// Check overlap with existing and also with other slots being added
			if HasTimeOverlap(existing, s) {
				return fmt.Errorf("availability overlap detected for day %d (%s-%s)", s.DayOfWeek, s.StartTime, s.EndTime)
			}
			// also check overlaps with previously added in this request
			for _, prev := range add {
				if prev == s {
					break
				}
				if prev.DayOfWeek == s.DayOfWeek && HasTimeOverlap([]models.CleanerAvailability{prev}, s) {
					return fmt.Errorf("availability overlap within add payload for day %d", s.DayOfWeek)
				}
			}
			if err := tx.Create(&s).Error; err != nil {
				return err
			}
			existing = append(existing, s)
		}

		// Validate updates: ensure ownership and no overlaps
		for _, upd := range update {
			var row models.CleanerAvailability
			if err := tx.First(&row, "id = ? AND cleaner_id = ?", upd.ID, cleanerID).Error; err != nil {
				if err == gorm.ErrRecordNotFound {
					return fmt.Errorf("availability id %s not found", upd.ID.String())
				}
				return err
			}
			// apply fields
			newSlot := row
			if upd.StartTime != "" {
				newSlot.StartTime = upd.StartTime
			}
			if upd.EndTime != "" {
				newSlot.EndTime = upd.EndTime
			}
			if parseTimeToMinutes(newSlot.StartTime) >= parseTimeToMinutes(newSlot.EndTime) {
				return fmt.Errorf("start_time must be before end_time for id %s", upd.ID.String())
			}
			// build list of existing slots excluding the one being updated
			others := []models.CleanerAvailability{}
			for _, ex := range existing {
				if ex.ID == newSlot.ID {
					continue
				}
				others = append(others, ex)
			}
			if HasTimeOverlap(others, newSlot) {
				return fmt.Errorf("availability overlap after update for id %s", upd.ID.String())
			}
			if err := tx.Model(&models.CleanerAvailability{}).Where("id = ?", newSlot.ID).Updates(map[string]interface{}{"start_time": newSlot.StartTime, "end_time": newSlot.EndTime}).Error; err != nil {
				return err
			}
			// refresh existing list
			existing = append(others, newSlot)
		}

		// soft-delete
		if len(deleteIDs) > 0 {
			if err := tx.Model(&models.CleanerAvailability{}).Where("id IN ? AND cleaner_id = ?", deleteIDs, cleanerID).Updates(map[string]interface{}{"is_active": false}).Error; err != nil {
				return err
			}
		}

		// return updated list
		if err := tx.Where("cleaner_id = ? AND is_active = ?", cleanerID, true).Order("day_of_week, start_time").Find(&result).Error; err != nil {
			return err
		}

		return nil
	})

	return result, err
}

// ManageServices handles additive and subtractive updates to cleaner services and returns updated list.
func ManageServices(cleanerID uuid.UUID, add []uuid.UUID, remove []uuid.UUID) ([]models.Service, map[string]interface{}, error) {
	db := database.DB

	warnings := map[string]interface{}{"skipped_add": []uuid.UUID{}}

	var updated []models.Service

	err := db.Transaction(func(tx *gorm.DB) error {
		// verify services to add exist and are active
		if len(add) > 0 {
			var existingOffers []models.CleanerService
			if err := tx.Where("cleaner_id = ?", cleanerID).Find(&existingOffers).Error; err != nil {
				return err
			}
			existingMap := map[uuid.UUID]bool{}
			for _, e := range existingOffers {
				existingMap[e.ServiceID] = true
			}

			for _, sid := range add {
				var svc models.Service
				if err := tx.First(&svc, "id = ? AND is_active = ?", sid, true).Error; err != nil {
					return fmt.Errorf("service %s not found or inactive", sid.String())
				}
				if existingMap[sid] {
					// skip duplicate
					// append to skipped list
					skipped := warnings["skipped_add"].([]uuid.UUID)
					skipped = append(skipped, sid)
					warnings["skipped_add"] = skipped
					continue
				}
				cs := models.CleanerService{CleanerID: cleanerID, ServiceID: sid}
				if err := tx.Create(&cs).Error; err != nil {
					return err
				}
			}
		}

		// remove
		if len(remove) > 0 {
			if err := tx.Where("cleaner_id = ? AND service_id IN ?", cleanerID, remove).Delete(&models.CleanerService{}).Error; err != nil {
				return err
			}
		}

		// ensure at least one service remains
		var count int64
		if err := tx.Model(&models.CleanerService{}).Where("cleaner_id = ?", cleanerID).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return fmt.Errorf("cleaner must have at least one service")
		}

		// return current services
		var svcIDs []uuid.UUID
		if err := tx.Model(&models.CleanerService{}).Where("cleaner_id = ?", cleanerID).Pluck("service_id", &svcIDs).Error; err != nil {
			return err
		}
		if len(svcIDs) > 0 {
			if err := tx.Where("id IN ?", svcIDs).Find(&updated).Error; err != nil {
				return err
			}
		}

		return nil
	})

	return updated, warnings, err
}

// GetPublicProfile returns the public view of a cleaner if approved.
func GetPublicProfile(cleanerUserID uuid.UUID) (map[string]interface{}, error) {
	db := database.DB

	var user models.User
	if err := db.First(&user, "id = ?", cleanerUserID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("not found")
		}
		return nil, err
	}

	var profile models.CleanerProfile
	if err := db.First(&profile, "user_id = ?", cleanerUserID).Error; err != nil {
		if err != gorm.ErrRecordNotFound {
			return nil, err
		}
		return nil, fmt.Errorf("not found")
	}

	if profile.Status != "approved" {
		return nil, fmt.Errorf("not found")
	}

	photoURL := strings.TrimSpace(user.ProfilePhotoURL)
	if photoURL == "" && profile.ProfilePhotoURL != nil {
		photoURL = strings.TrimSpace(*profile.ProfilePhotoURL)
	}

	// services: id + name so the frontend can key/icon-map them reliably
	type serviceSummary struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	svcSummaries := []serviceSummary{}
	var servicesList []models.Service
	if err := db.Table("cleaner_services").Select("services.*").
		Joins("left join services on services.id = cleaner_services.service_id").
		Where("cleaner_services.cleaner_id = ?", cleanerUserID).
		Find(&servicesList).Error; err == nil {
		for _, s := range servicesList {
			svcSummaries = append(svcSummaries, serviceSummary{ID: s.ID.String(), Name: s.Name})
		}
	}

	// raw active availability slots — frontend derives off-days from this,
	// day_of_week follows Go time.Weekday / JS Date.getDay() convention: 0=Sunday..6=Saturday
	var avail []models.CleanerAvailability
	if err := db.Where("cleaner_id = ? AND is_active = ?", cleanerUserID, true).
		Order("day_of_week, start_time").Find(&avail).Error; err != nil {
		return nil, err
	}
	availSlots := make([]map[string]interface{}, 0, len(avail))
	for _, a := range avail {
		availSlots = append(availSlots, map[string]interface{}{
			"day_of_week": a.DayOfWeek,
			"start_time":  a.StartTime,
			"end_time":    a.EndTime,
		})
	}

	// recent 3 reviews
	var reviews []models.Review
	if err := db.Where("cleaner_id = ?", cleanerUserID).Order("created_at desc").Limit(3).Find(&reviews).Error; err != nil {
		return nil, err
	}
	recent := []map[string]interface{}{}
	for _, r := range reviews {
		recent = append(recent, map[string]interface{}{"rating": r.Rating, "comment": r.Comment, "created_at": r.CreatedAt})
	}

	out := map[string]interface{}{
		"id":                   cleanerUserID.String(),
		"full_name":            user.FullName,
		"profile_photo_url":    photoURL,
		"bio":                  profile.Bio,
		"average_rating":       profile.AverageRating,
		"total_jobs_completed": profile.TotalJobsCompleted,
		"response_rate":        profile.ResponseRate,
		"status":               profile.Status,
		"member_since":         user.CreatedAt, // full timestamp, not just year
		"services":             svcSummaries,
		"availability":         availSlots,
		"recent_reviews":       recent,
	}

	return out, nil
}

// add near the other helpers in booking_service.go

func getBookingCleanerSummary(cleanerID uuid.UUID) (*dto.BookingCleanerSummary, error) {
	var user models.User
	if err := database.DB.Select("full_name, profile_photo_url").First(&user, "id = ?", cleanerID).Error; err != nil {
		return nil, err
	}

	profilePhotoURL := func() *string {
		if strings.TrimSpace(user.ProfilePhotoURL) == "" {
			return nil
		}
		value := user.ProfilePhotoURL
		return &value
	}()

	var profile models.CleanerProfile
	if err := database.DB.Where("user_id = ?", cleanerID).First(&profile).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// cleaner assigned but has no profile row yet — degrade gracefully while
			// still surfacing any user-uploaded profile photo.
			return &dto.BookingCleanerSummary{
				ID:              cleanerID.String(),
				FullName:        user.FullName,
				ProfilePhotoURL: profilePhotoURL,
			}, nil
		}
		return nil, err
	}
	if profile.ProfilePhotoURL != nil && strings.TrimSpace(*profile.ProfilePhotoURL) != "" {
		profilePhotoURL = profile.ProfilePhotoURL
	}

	return &dto.BookingCleanerSummary{
		ID:                 cleanerID.String(),
		FullName:           user.FullName,
		ProfilePhotoURL:    profilePhotoURL,
		AverageRating:      profile.AverageRating,
		TotalJobsCompleted: int64(profile.TotalJobsCompleted),
		ResponseRate:       int(profile.ResponseRate),
		Status:             profile.Status,
	}, nil
}

// GetReviewsForCleaner returns paginated reviews list and meta.
func GetReviewsForCleaner(cleanerID uuid.UUID, page int, limit int, ratingFilter *int) ([]map[string]interface{}, map[string]interface{}, error) {
	db := database.DB
	if page < 1 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 10
	}
	offset := (page - 1) * limit

	// base query
	q := db.Model(&models.Review{}).Where("cleaner_id = ?", cleanerID)
	if ratingFilter != nil {
		q = q.Where("rating = ?", *ratingFilter)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, nil, err
	}

	var rows []models.Review
	if err := q.Order("created_at desc").Offset(offset).Limit(limit).Find(&rows).Error; err != nil {
		return nil, nil, err
	}

	out := []map[string]interface{}{}
	for _, r := range rows {
		// join booking to get service name and scheduled_date
		var booking models.Booking
		_ = db.First(&booking, "id = ?", r.BookingID).Error
		var svc models.Service
		_ = db.First(&svc, "id = ?", booking.ServiceID).Error

		out = append(out, map[string]interface{}{
			"rating":         r.Rating,
			"comment":        r.Comment,
			"created_at":     r.CreatedAt,
			"service_name":   svc.Name,
			"scheduled_date": booking.ScheduledDate,
		})
	}

	// average rating convenience
	var avg float64
	_ = db.Model(&models.Review{}).Select("AVG(rating)").Where("cleaner_id = ?", cleanerID).Scan(&avg).Error
	meta := map[string]interface{}{
		"total":          total,
		"page":           page,
		"limit":          limit,
		"total_pages":    int(math.Ceil(float64(total) / float64(limit))),
		"average_rating": avg,
	}

	return out, meta, nil
}
