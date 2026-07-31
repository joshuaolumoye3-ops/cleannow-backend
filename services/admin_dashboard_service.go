package services

import (
	"errors"
	"fmt"
	"time"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
)

// GetAdminDashboardStats returns live platform summary metrics for admin dashboards.
// Revenue is counted only from bookings that have reached COMPLETED or REVIEWED status,
// because held-but-not-yet-earned payments are not treated as realized revenue here.
func GetAdminDashboardStats() (map[string]interface{}, error) {
	db := database.DB

	var clientsTotal int64
	if err := db.Model(&models.User{}).
		Where("role = ?", models.RoleClient).
		Count(&clientsTotal).Error; err != nil {
		return nil, err
	}

	var cleanersTotal int64
	if err := db.Model(&models.User{}).
		Where("role = ?", models.RoleCleaner).
		Count(&cleanersTotal).Error; err != nil {
		return nil, err
	}

	var approvedCleaners int64
	if err := db.Model(&models.CleanerProfile{}).
		Joins("JOIN users ON users.id = cleaner_profiles.user_id").
		Where("users.role = ? AND cleaner_profiles.status = ?", models.RoleCleaner, "approved").
		Count(&approvedCleaners).Error; err != nil {
		return nil, err
	}

	var underReviewCleaners int64
	if err := db.Model(&models.CleanerProfile{}).
		Joins("JOIN users ON users.id = cleaner_profiles.user_id").
		Where("users.role = ? AND cleaner_profiles.status = ?", models.RoleCleaner, "under_review").
		Count(&underReviewCleaners).Error; err != nil {
		return nil, err
	}

	var rejectedCleaners int64
	if err := db.Model(&models.CleanerProfile{}).
		Joins("JOIN users ON users.id = cleaner_profiles.user_id").
		Where("users.role = ? AND cleaner_profiles.status = ?", models.RoleCleaner, "rejected").
		Count(&rejectedCleaners).Error; err != nil {
		return nil, err
	}

	var suspendedCleaners int64
	if err := db.Model(&models.CleanerProfile{}).
		Joins("JOIN users ON users.id = cleaner_profiles.user_id").
		Where("users.role = ? AND cleaner_profiles.is_active = ?", models.RoleCleaner, false).
		Count(&suspendedCleaners).Error; err != nil {
		return nil, err
	}

	var bookingTotal int64
	if err := db.Model(&models.Booking{}).Count(&bookingTotal).Error; err != nil {
		return nil, err
	}

	var bookingUpcoming int64
	if err := db.Model(&models.Booking{}).
		Where("status IN ?", []string{string(dto.BookingStatusPaymentHeld), string(dto.BookingStatusMatching), string(dto.BookingStatusConfirmed), string(dto.BookingStatusOnTheWay)}).
		Count(&bookingUpcoming).Error; err != nil {
		return nil, err
	}

	var bookingInProgress int64
	if err := db.Model(&models.Booking{}).
		Where("status = ?", string(dto.BookingStatusInProgress)).
		Count(&bookingInProgress).Error; err != nil {
		return nil, err
	}

	var bookingCompleted int64
	if err := db.Model(&models.Booking{}).
		Where("status IN ?", []string{string(dto.BookingStatusCompleted), string(dto.BookingStatusReviewed)}).
		Count(&bookingCompleted).Error; err != nil {
		return nil, err
	}

	var bookingCancelled int64
	if err := db.Model(&models.Booking{}).
		Where("status IN ?", []string{string(dto.BookingStatusCancelledFullRefund), string(dto.BookingStatusCancelledWithFee), string(dto.BookingStatusBookingExpired)}).
		Count(&bookingCancelled).Error; err != nil {
		return nil, err
	}

	var bookingDisputed int64
	if err := db.Model(&models.Dispute{}).
		Where("status != ?", DisputeStatusResolved).
		Count(&bookingDisputed).Error; err != nil {
		return nil, err
	}

	var allTimeRevenue int64
	if err := db.Model(&models.Booking{}).
		Select("COALESCE(SUM(total_price),0)").
		Where("status IN ?", []string{string(dto.BookingStatusCompleted), string(dto.BookingStatusReviewed)}).
		Scan(&allTimeRevenue).Error; err != nil {
		return nil, err
	}

	now := time.Now()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())

	var currentMonthRevenue int64
	if err := db.Model(&models.Booking{}).
		Select("COALESCE(SUM(total_price),0)").
		Where("status IN ?", []string{string(dto.BookingStatusCompleted), string(dto.BookingStatusReviewed)}).
		Where("created_at >= ?", monthStart).
		Scan(&currentMonthRevenue).Error; err != nil {
		return nil, err
	}

	var pendingCleanerApplications int64
	if err := db.Model(&models.CleanerProfile{}).
		Joins("JOIN users ON users.id = cleaner_profiles.user_id").
		Where("users.role = ? AND cleaner_profiles.status = ?", models.RoleCleaner, "under_review").
		Count(&pendingCleanerApplications).Error; err != nil {
		return nil, err
	}

	settings, err := GetPlatformSettings()
	if err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"clients": map[string]interface{}{
			"total": clientsTotal,
		},
		"cleaners": map[string]interface{}{
			"total":        cleanersTotal,
			"approved":     approvedCleaners,
			"under_review": underReviewCleaners,
			"rejected":     rejectedCleaners,
			"suspended":    suspendedCleaners,
		},
		"bookings": map[string]interface{}{
			"total":       bookingTotal,
			"upcoming":    bookingUpcoming,
			"in_progress": bookingInProgress,
			"completed":   bookingCompleted,
			"cancelled":   bookingCancelled,
			"disputed":    bookingDisputed,
		},
		"revenue": map[string]interface{}{
			"all_time":      allTimeRevenue,
			"current_month": currentMonthRevenue,
			"currency":      settings.Currency,
		},
		"pending_cleaner_applications": pendingCleanerApplications,
	}, nil
}

func GetAdminDashboardChart(startDate, endDate time.Time, granularity string) (map[string]interface{}, error) {
	if granularity != "day" {
		return nil, errors.New("granularity currently supports only day")
	}

	// Chart revenue is attributed to the booking's created_at date for consistency with
	// platform activity reporting. This is a product decision and may be revisited
	// if the client prefers revenue recognition by completion date.
	rows := []struct {
		Date          time.Time
		BookingsCount int64
		Revenue       int64
	}{}

	queryStart := time.Date(startDate.Year(), startDate.Month(), startDate.Day(), 0, 0, 0, 0, startDate.Location())
	queryEnd := time.Date(endDate.Year(), endDate.Month(), endDate.Day(), 0, 0, 0, 0, endDate.Location()).AddDate(0, 0, 1)

	if err := database.DB.Table("bookings").
		Select("DATE(created_at) AS date, COUNT(*) AS bookings_count, COALESCE(SUM(total_price),0) AS revenue").
		Where("created_at >= ? AND created_at < ? AND status IN ?", queryStart, queryEnd, []string{string(dto.BookingStatusCompleted), string(dto.BookingStatusReviewed)}).
		Group("DATE(created_at)").
		Order("DATE(created_at) asc").
		Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("querying dashboard chart: %w", err)
	}

	indexed := make(map[string]map[string]interface{})
	for _, row := range rows {
		indexed[row.Date.Format("2006-01-02")] = map[string]interface{}{
			"date":           row.Date.Format("2006-01-02"),
			"bookings_count": row.BookingsCount,
			"revenue":        row.Revenue,
		}
	}

	series := make([]map[string]interface{}, 0, int(endDate.Sub(startDate).Hours()/24)+1)
	for d := queryStart; !d.After(endDate); d = d.AddDate(0, 0, 1) {
		key := d.Format("2006-01-02")
		if item, ok := indexed[key]; ok {
			series = append(series, item)
			continue
		}
		series = append(series, map[string]interface{}{
			"date":           key,
			"bookings_count": 0,
			"revenue":        0,
		})
	}

	return map[string]interface{}{
		"start_date": startDate.Format("2006-01-02"),
		"end_date":   endDate.Format("2006-01-02"),
		"series":     series,
	}, nil
}
