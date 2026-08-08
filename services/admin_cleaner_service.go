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
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func GetAdminCleaners(ctx *gin.Context, query dto.AdminCleanerListQuery) (interface{}, error) {
	if query.Limit == 0 {
		query.Limit = 20
	}

	var results []struct {
		ID            uuid.UUID
		FullName      string
		Email         string
		PhoneNumber   string
		Status        string
		CreatedAt     time.Time
		AverageRating float64
		TotalJobs     int64
	}

	db := database.DB.Model(&models.User{}).
		Select("users.id, users.full_name, users.email, users.phone AS phone_number, cleaner_profiles.status, cleaner_profiles.created_at, cleaner_profiles.average_rating, cleaner_profiles.total_jobs_completed").
		Joins("left join cleaner_profiles on cleaner_profiles.user_id = users.id").
		Where("users.role = ?", "cleaner")

	if query.Status != "" {
		db = db.Where("cleaner_profiles.status = ?", query.Status)
	}

	if query.Search != "" {
		search := fmt.Sprintf("%%%s%%", strings.TrimSpace(query.Search))
		db = db.Where("users.full_name LIKE ? OR users.email LIKE ?", search, search)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, err
	}

	if err := db.Order("cleaner_profiles.created_at desc").Limit(query.Limit).Offset(query.Offset).Scan(&results).Error; err != nil {
		return nil, err
	}

	cleaners := make([]map[string]interface{}, 0, len(results))
	for _, row := range results {
		rate, tier, _ := GetCommissionRateAndSource(row.ID, nil)
		cleaners = append(cleaners, map[string]interface{}{
			"id":                    row.ID,
			"full_name":             row.FullName,
			"email":                 row.Email,
			"phone_number":          row.PhoneNumber,
			"status":                row.Status,
			"created_at":            row.CreatedAt,
			"average_rating":        row.AverageRating,
			"completed_jobs":        row.TotalJobs,
			"tier":                  tier,
			"commission_rate":       rate,
			"commission_percentage": int(math.Round(rate * 100)),
		})
	}

	return gin.H{"total": total, "cleaners": cleaners}, nil
}

func ListAdminCleaners(status, search string, page, limit int) ([]map[string]interface{}, map[string]interface{}, error) {
	if page < 1 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 100
	}

	query := database.DB.Model(&models.User{}).
		Select("users.id, users.full_name, users.email, users.phone AS phone_number, cleaner_profiles.status, cleaner_profiles.created_at, cleaner_profiles.average_rating, cleaner_profiles.total_jobs_completed").
		Joins("left join cleaner_profiles on cleaner_profiles.user_id = users.id").
		Where("users.role = ?", "cleaner")

	if status != "" {
		query = query.Where("cleaner_profiles.status = ?", status)
	}
	if search != "" {
		pattern := fmt.Sprintf("%%%s%%", strings.TrimSpace(search))
		query = query.Where("users.full_name LIKE ? OR users.email LIKE ?", pattern, pattern)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, nil, err
	}

	var results []struct {
		ID            uuid.UUID
		FullName      string
		Email         string
		PhoneNumber   string
		Status        string
		CreatedAt     time.Time
		AverageRating float64
		TotalJobs     int64
	}
	if err := query.Order("cleaner_profiles.created_at desc").Offset((page - 1) * limit).Limit(limit).Scan(&results).Error; err != nil {
		return nil, nil, err
	}

	items := make([]map[string]interface{}, 0, len(results))
	for _, row := range results {
		rate, tier, _ := GetCommissionRateAndSource(row.ID, nil)
		items = append(items, map[string]interface{}{
			"id":                    row.ID,
			"full_name":             row.FullName,
			"email":                 row.Email,
			"phone_number":          row.PhoneNumber,
			"status":                row.Status,
			"created_at":            row.CreatedAt,
			"average_rating":        row.AverageRating,
			"completed_jobs":        row.TotalJobs,
			"tier":                  tier,
			"commission_rate":       rate,
			"commission_percentage": int(math.Round(rate * 100)),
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

func GetAdminCleanerDetail(ctx *gin.Context, cleanerID string) (interface{}, error) {
	id, err := uuid.Parse(cleanerID)
	if err != nil {
		return nil, errors.New("invalid cleaner id")
	}

	var profile models.CleanerProfile
	if err := database.DB.First(&profile, "user_id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("cleaner not found")
		}
		return nil, err
	}

	var user models.User
	if err := database.DB.First(&user, "id = ?", id).Error; err != nil {
		return nil, err
	}

	rate, tier, source := GetCommissionRateAndSource(id, nil)

	var activeBookings int64
	database.DB.Model(&models.Booking{}).
		Where("cleaner_id = ? AND status IN ?", id, []string{"assigned", "in_progress", "accepted", "on_the_way", "awaiting_payment"}).
		Count(&activeBookings)

	var lastBookings []models.Booking
	database.DB.Where("cleaner_id = ?", id).
		Order("created_at desc").
		Limit(10).
		Find(&lastBookings)

	var bankDetail models.BankDetail
	database.DB.Where("cleaner_id = ?", id).First(&bankDetail)

	var servicesList []models.CleanerService
	database.DB.Where("cleaner_id = ?", id).Find(&servicesList)

	documents, _ := GetAdminCleanerDocuments(ctx, cleanerID)

	return gin.H{
		"cleaner": map[string]interface{}{
			"id":                user.ID,
			"full_name":         user.FullName,
			"email":             user.Email,
			"phone_number":      user.Phone,
			"status":            profile.Status,
			"is_active":         profile.IsActive,
			"average_rating":    profile.AverageRating,
			"completed_jobs":    profile.TotalJobsCompleted,
			"active_bookings":       activeBookings,
			"tier":                  tier,
			"commission_rate":       rate,
			"commission_percentage": int(math.Round(rate * 100)),
			"commission_source":     source,
			"bank_details":      bankDetail,
			"services":          servicesList,
			"documents":         documents,
			"last_bookings":     lastBookings,
		},
	}, nil
}

func GetAdminCleanerDocuments(ctx *gin.Context, cleanerID string) (interface{}, error) {
	id, err := uuid.Parse(cleanerID)
	if err != nil {
		return nil, errors.New("invalid cleaner id")
	}

	var documents []models.CleanerDocument
	if err := database.DB.Where("cleaner_id = ?", id).Find(&documents).Error; err != nil {
		return nil, err
	}

	return documents, nil
}

func ApproveCleaner(ctx *gin.Context, cleanerID string) (interface{}, error) {
	id, err := uuid.Parse(cleanerID)
	if err != nil {
		return nil, errors.New("invalid cleaner id")
	}

	var profile models.CleanerProfile
	if err := database.DB.First(&profile, "user_id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("cleaner not found")
		}
		return nil, err
	}

	if profile.Status == "approved" && profile.IsActive {
		return nil, errors.New("cleaner is already approved")
	}

	profile.Status = "approved"
	profile.IsActive = true

	if err := database.DB.Save(&profile).Error; err != nil {
		return nil, err
	}

	_ = DispatchNotification(DispatchParams{
		UserID:    id.String(),
		EventType: models.EventCleanerApplicationApproved,
		Title:     "Cleaner application approved",
		Body:      "Your cleaner account has been approved and is now active.",
		Data:      map[string]interface{}{},
	}, database.DB)

	return profile, nil
}

func RejectCleaner(ctx *gin.Context, cleanerID string, reason string) (interface{}, error) {
	id, err := uuid.Parse(cleanerID)
	if err != nil {
		return nil, errors.New("invalid cleaner id")
	}

	var profile models.CleanerProfile
	if err := database.DB.First(&profile, "user_id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("cleaner not found")
		}
		return nil, err
	}

	if profile.Status == "rejected" {
		return nil, errors.New("cleaner has already been rejected")
	}

	profile.Status = "rejected"
	profile.IsActive = false

	if err := database.DB.Save(&profile).Error; err != nil {
		return nil, err
	}

	_ = DispatchNotification(DispatchParams{
		UserID:    id.String(),
		EventType: models.EventCleanerApplicationRejected,
		Title:     "Cleaner application rejected",
		Body:      fmt.Sprintf("Your cleaner application was rejected: %s", strings.TrimSpace(reason)),
		Data:      map[string]interface{}{},
	}, database.DB)

	return profile, nil
}

func SuspendCleaner(ctx *gin.Context, cleanerID string, reason string) (interface{}, error) {
	id, err := uuid.Parse(cleanerID)
	if err != nil {
		return nil, errors.New("invalid cleaner id")
	}

	var profile models.CleanerProfile
	if err := database.DB.First(&profile, "user_id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("cleaner not found")
		}
		return nil, err
	}

	if !profile.IsActive || profile.Status == "suspended" {
		return nil, errors.New("cleaner is already suspended")
	}

	profile.Status = "suspended"
	profile.IsActive = false

	if err := database.DB.Save(&profile).Error; err != nil {
		return nil, err
	}

	_ = DispatchNotification(DispatchParams{
		UserID:    id.String(),
		EventType: models.EventCleanerAccountSuspended,
		Title:     "Cleaner account suspended",
		Body:      fmt.Sprintf("Your cleaner account has been suspended: %s", strings.TrimSpace(reason)),
		Data:      map[string]interface{}{},
	}, database.DB)

	return profile, nil
}

func UnsuspendCleaner(ctx *gin.Context, cleanerID string) (interface{}, error) {
	id, err := uuid.Parse(cleanerID)
	if err != nil {
		return nil, errors.New("invalid cleaner id")
	}

	var profile models.CleanerProfile
	if err := database.DB.First(&profile, "user_id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("cleaner not found")
		}
		return nil, err
	}

	if profile.IsActive && profile.Status == "approved" {
		return nil, errors.New("cleaner is already active")
	}

	profile.Status = "approved"
	profile.IsActive = true

	if err := database.DB.Save(&profile).Error; err != nil {
		return nil, err
	}

	_ = DispatchNotification(DispatchParams{
		UserID:    id.String(),
		EventType: models.EventCleanerAccountUnsuspended,
		Title:     "Cleaner account restored",
		Body:      "Your cleaner account has been reinstated.",
		Data:      map[string]interface{}{},
	}, database.DB)

	return profile, nil
}

func AdjustCleanerCommission(ctx *gin.Context, cleanerID string, rate float64, tierName *string) (interface{}, error) {
	id, err := uuid.Parse(cleanerID)
	if err != nil {
		return nil, errors.New("invalid cleaner id")
	}

	if rate < 0 || rate > 1 {
		return nil, errors.New("commission rate must be between 0 and 1")
	}

	return setCleanerCommissionRule(id, rate, tierName)
}

func setCleanerCommissionRule(cleanerID uuid.UUID, rate float64, tierName *string) (*models.CommissionRule, error) {
	return setRule(database.DB, cleanerID, rate, tierName)
}

func setRule(db *gorm.DB, cleanerID uuid.UUID, rate float64, tierName *string) (*models.CommissionRule, error) {
	id := cleanerID.String()
	return SetActiveCommissionRule(&id, rate, tierName, db)
}

func ReassignCleanerJobs(ctx *gin.Context, cleanerID string) (interface{}, error) {
	id, err := uuid.Parse(cleanerID)
	if err != nil {
		return nil, errors.New("invalid cleaner id")
	}

	var bookings []models.Booking
	if err := database.DB.Where("cleaner_id = ? AND status IN ?", id, []string{"assigned", "accepted", "on_the_way"}).Find(&bookings).Error; err != nil {
		return nil, err
	}

	if len(bookings) == 0 {
		return gin.H{"reassigned_count": 0}, nil
	}

	for _, booking := range bookings {
		booking.CleanerID = nil
		booking.Status = "searching_cleaner"
		if err := database.DB.Save(&booking).Error; err != nil {
			return nil, err
		}
		_ = DispatchNotification(DispatchParams{
			UserID:    booking.ClientID.String(),
			EventType: models.EventBookingReassignedSearchingNewCleaner,
			Title:     "Booking reassigned",
			Body:      "Your booking is being reassigned to a new cleaner.",
			Data:      map[string]interface{}{},
		}, database.DB)
	}

	return gin.H{"reassigned_count": len(bookings)}, nil
}

func DeleteCleaner(ctx *gin.Context, cleanerID string) (interface{}, error) {
	id, err := uuid.Parse(cleanerID)
	if err != nil {
		return nil, errors.New("invalid cleaner id")
	}

	var activeCount int64
	database.DB.Model(&models.Booking{}).
		Where("cleaner_id = ? AND status IN ?", id, []string{"assigned", "accepted", "in_progress", "on_the_way", "awaiting_payment"}).
		Count(&activeCount)

	if activeCount > 0 {
		return nil, errors.New("cannot delete cleaner with active bookings")
	}

	return deleteCleanerRecords(id)
}

func deleteCleanerRecords(cleanerID uuid.UUID) (interface{}, error) {
	tx := database.DB.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	if tx.Error != nil {
		return nil, tx.Error
	}

	if err := tx.Delete(&models.CleanerProfile{}, "user_id = ?", cleanerID).Error; err != nil {
		tx.Rollback()
		return nil, err
	}

	if err := tx.Delete(&models.User{}, "id = ?", cleanerID).Error; err != nil {
		tx.Rollback()
		return nil, err
	}

	if err := tx.Commit().Error; err != nil {
		return nil, err
	}

	return gin.H{"deleted": true}, nil
}

func getCleanerCommissionRule(cleanerID uuid.UUID, db *gorm.DB) (*models.CommissionRule, error) {
	id := cleanerID.String()
	return GetActiveCommissionRule(&id, db)
}

// GetCommissionRateAndSource resolves the effective commission rate for a specific
// cleaner, along with the tier that rate is based on and where it came from.
//
// Resolution order matches GetCommissionRate (wallet_service.go):
//  1. A per-cleaner override rule (commission_rules.cleaner_id = this cleaner)
//  2. The platform-wide default override rule (commission_rules.cleaner_id IS NULL),
//     set via PUT /api/v1/admin/commission
//  3. The cleaner's tier-based commission rate from platform settings
func GetCommissionRateAndSource(cleanerID uuid.UUID, db *gorm.DB) (float64, CleanerTier, string) {
	if db == nil {
		db = database.DB
	}

	tier, tierErr := GetCleanerTier(cleanerID.String(), db)
	if tierErr != nil {
		tier = TierStandard
	}

	rule, err := getCleanerCommissionRule(cleanerID, db)
	if err == nil && rule != nil && rule.CleanerID != nil && *rule.CleanerID == cleanerID {
		return rule.Rate, tier, "override"
	}

	if defaultRule, err := GetActiveCommissionRule(nil, db); err == nil && defaultRule != nil && defaultRule.CleanerID == nil {
		return defaultRule.Rate, tier, "platform_default"
	}

	if tierErr == nil {
		return GetCommissionRateByTier(tier, db), tier, "platform_settings"
	}

	return 0.20, TierStandard, "default"
}
