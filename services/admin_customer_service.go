package services

import (
	"fmt"
	"strings"
	"time"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/dto"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func ListAdminCustomers(status, search string, page, limit int) ([]map[string]interface{}, map[string]interface{}, error) {
	if page < 1 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	query := database.DB.Model(&models.User{}).Where("role = ?", models.RoleClient)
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

	userIDs := make([]uuid.UUID, 0, len(users))
	for _, u := range users {
		userIDs = append(userIDs, u.ID)
	}

	stats := make(map[uuid.UUID]map[string]interface{})
	if len(userIDs) > 0 {
		var rows []struct {
			ClientID      uuid.UUID
			TotalBookings int64
			TotalSpent    int64
		}
		if err := database.DB.Table("bookings").Select("client_id, COUNT(*) as total_bookings, COALESCE(SUM(total_price),0) as total_spent").
			Where("status IN ?", []string{string(dto.BookingStatusCompleted), string(dto.BookingStatusReviewed)}).
			Where("client_id IN ?", userIDs).
			Group("client_id").Scan(&rows).Error; err != nil {
			return nil, nil, err
		}
		for _, row := range rows {
			stats[row.ClientID] = map[string]interface{}{
				"total_bookings_count": row.TotalBookings,
				"total_spent":          row.TotalSpent,
			}
		}
	}

	items := make([]map[string]interface{}, 0, len(users))
	for _, u := range users {
		summary := map[string]interface{}{
			"id":                   u.ID,
			"full_name":            u.FullName,
			"email":                u.Email,
			"phone":                u.Phone,
			"is_active":            u.IsActive,
			"created_at":           u.CreatedAt,
			"total_bookings_count": int64(0),
			"total_spent":          int64(0),
		}
		if s, ok := stats[u.ID]; ok {
			summary["total_bookings_count"] = s["total_bookings_count"]
			summary["total_spent"] = s["total_spent"]
		}
		items = append(items, summary)
	}

	meta := map[string]interface{}{
		"total":       total,
		"page":        page,
		"limit":       limit,
		"total_pages": (total + int64(limit) - 1) / int64(limit),
	}

	return items, meta, nil
}

func GetAdminCustomerDetail(customerID string) (map[string]interface{}, error) {
	id, err := uuid.Parse(customerID)
	if err != nil {
		return nil, err
	}

	var user models.User
	if err := database.DB.Where("id = ? AND role = ?", id, models.RoleClient).First(&user).Error; err != nil {
		return nil, err
	}

	var addresses []models.Address
	if err := database.DB.Where("user_id = ?", id).Order("created_at desc").Find(&addresses).Error; err != nil {
		return nil, err
	}

	var paymentMethods []models.PaymentMethod
	if err := database.DB.Where("user_id = ?", id).Order("created_at desc").Find(&paymentMethods).Error; err != nil {
		return nil, err
	}

	pmRows := make([]map[string]interface{}, 0, len(paymentMethods))
	for _, pm := range paymentMethods {
		pmRows = append(pmRows, map[string]interface{}{
			"id":         pm.ID,
			"provider":   pm.Provider,
			"last4":      pm.Last4,
			"is_default": pm.IsDefault,
			"created_at": pm.CreatedAt,
		})
	}

	type bookingRow struct {
		ID            uuid.UUID
		Status        string
		ScheduledDate time.Time
		TotalPrice    int64
		ServiceName   string
		CleanerName   *string
	}

	var bookings []bookingRow
	if err := database.DB.Table("bookings").Select(
		"bookings.id, bookings.status, bookings.scheduled_date, bookings.total_price, services.name as service_name, users.full_name as cleaner_name",
	).
		Joins("JOIN services ON services.id = bookings.service_id").
		Joins("LEFT JOIN users ON users.id = bookings.cleaner_id").
		Where("bookings.client_id = ?", id).
		Order("bookings.created_at desc").
		Limit(20).
		Scan(&bookings).Error; err != nil {
		return nil, err
	}

	bookingRows := make([]map[string]interface{}, 0, len(bookings))
	for _, row := range bookings {
		bookingRows = append(bookingRows, map[string]interface{}{
			"id":             row.ID,
			"status":         row.Status,
			"scheduled_date": row.ScheduledDate,
			"total_price":    row.TotalPrice,
			"service_name":   row.ServiceName,
			"cleaner_name":   row.CleanerName,
		})
	}

	var totals struct {
		TotalBookings int64
		TotalSpent    int64
	}
	if err := database.DB.Table("bookings").Select("COUNT(*) as total_bookings, COALESCE(SUM(total_price),0) as total_spent").
		Where("client_id = ? AND status IN ?", id, []string{string(dto.BookingStatusCompleted), string(dto.BookingStatusReviewed)}).
		Scan(&totals).Error; err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"id":                   user.ID,
		"full_name":            user.FullName,
		"email":                user.Email,
		"phone":                user.Phone,
		"is_active":            user.IsActive,
		"suspension_reason":    user.SuspensionReason,
		"created_at":           user.CreatedAt,
		"addresses":            addresses,
		"payment_methods":      pmRows,
		"booking_history":      bookingRows,
		"total_bookings_count": totals.TotalBookings,
		"total_spent":          totals.TotalSpent,
	}, nil
}

func SendAdminCustomerMessage(customerID, adminID, title, body string) error {
	var user models.User
	if err := database.DB.Where("id = ? AND role = ?", customerID, models.RoleClient).First(&user).Error; err != nil {
		return err
	}

	return DispatchNotification(DispatchParams{
		UserID:    customerID,
		EventType: models.EventAdminMessage,
		Title:     title,
		Body:      body,
		Data: map[string]interface{}{
			"sent_by_admin_id": adminID,
		},
	}, nil)
}

func SuspendAdminCustomer(customerID, reason, adminID string) error {
	id, err := uuid.Parse(customerID)
	if err != nil {
		return err
	}

	return database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.User{}).
			Where("id = ?", id).
			Updates(map[string]interface{}{"is_active": false, "suspension_reason": reason}).Error; err != nil {
			return err
		}

		return DispatchNotification(DispatchParams{
			UserID:    customerID,
			EventType: models.EventAdminMessage,
			Title:     "Account suspended",
			Body:      "Your account has been suspended. Contact support for assistance.",
			Data: map[string]interface{}{
				"sent_by_admin_id":  adminID,
				"suspension_reason": reason,
			},
		}, tx)
	})
}

func UnsuspendAdminCustomer(customerID, notes, adminID string) error {
	id, err := uuid.Parse(customerID)
	if err != nil {
		return err
	}

	return database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.User{}).
			Where("id = ?", id).
			Updates(map[string]interface{}{"is_active": true, "suspension_reason": nil}).Error; err != nil {
			return err
		}

		return DispatchNotification(DispatchParams{
			UserID:    customerID,
			EventType: models.EventAdminMessage,
			Title:     "Account reinstated",
			Body:      "Your account has been unsuspended. You can now access the app again.",
			Data: map[string]interface{}{
				"sent_by_admin_id": adminID,
				"notes":            notes,
			},
		}, tx)
	})
}

func DeleteAdminCustomer(customerID, reason string) error {
	id, err := uuid.Parse(customerID)
	if err != nil {
		return err
	}

	var count int64
	if err := database.DB.Model(&models.Booking{}).
		Where("client_id = ? AND status NOT IN ?", id, []string{string(dto.BookingStatusCompleted), string(dto.BookingStatusReviewed), string(dto.BookingStatusCancelledFullRefund), string(dto.BookingStatusCancelledWithFee), string(dto.BookingStatusBookingExpired)}).
		Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("cannot delete customer with %d active or pending bookings", count)
	}

	tx := database.DB.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()
	if tx.Error != nil {
		return tx.Error
	}

	if err := tx.Delete(&models.ClientProfile{}, "user_id = ?", id).Error; err != nil {
		tx.Rollback()
		return err
	}
	if err := tx.Delete(&models.Address{}, "user_id = ?", id).Error; err != nil {
		tx.Rollback()
		return err
	}
	if err := tx.Delete(&models.PaymentMethod{}, "user_id = ?", id).Error; err != nil {
		tx.Rollback()
		return err
	}
	if err := tx.Delete(&models.User{}, "id = ?", id).Error; err != nil {
		tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	return nil
}
