package services

import (
	"encoding/json"
	"errors"
	"log"
	"time"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	notificationBroadcastBatchSize = 200
)

type adminNotificationBroadcastRequest struct {
	Title          string
	Body           string
	Segment        string
	SpecificUserID string
}

func SendAdminNotificationBroadcast(title, body, segment, specificUserID, adminID string) (map[string]interface{}, error) {
	if adminID == "" {
		return nil, errors.New("admin id is required")
	}

	targetIDs, err := resolveBroadcastRecipientIDs(segment, specificUserID)
	if err != nil {
		return nil, err
	}
	if len(targetIDs) == 0 {
		return nil, errors.New("no active recipients found for selected segment")
	}

	broadcastID := uuid.New()
	dataPayload, _ := json.Marshal(map[string]string{"broadcast_id": broadcastID.String()})

	requestPayload := adminNotificationBroadcastRequest{
		Title:          title,
		Body:           body,
		Segment:        segment,
		SpecificUserID: specificUserID,
	}

	broadcast := models.NotificationBroadcast{
		ID:             broadcastID,
		Title:          title,
		Body:           body,
		Segment:        segment,
		RecipientCount: len(targetIDs),
		SentByAdminID:  parseUUID(adminID),
		SentAt:         time.Now().UTC(),
	}

	return runNotificationBroadcastTx(requestPayload, broadcast, dataPayload, targetIDs)
}

func runNotificationBroadcastTx(req adminNotificationBroadcastRequest, broadcast models.NotificationBroadcast, dataPayload []byte, targetIDs []uuid.UUID) (map[string]interface{}, error) {
	result := map[string]interface{}{}

	err := database.DB.Transaction(func(tx *gorm.DB) error {
		notifications := make([]models.Notification, 0, len(targetIDs))
		for _, uid := range targetIDs {
			notifications = append(notifications, models.Notification{
				UserID:    uid,
				EventType: models.EventAdminBroadcast,
				Title:     req.Title,
				Body:      req.Body,
				Data:      string(dataPayload),
			})
		}

		if err := tx.CreateInBatches(&notifications, notificationBroadcastBatchSize).Error; err != nil {
			return err
		}

		if err := tx.Create(&broadcast).Error; err != nil {
			return err
		}

		result["broadcast_id"] = broadcast.ID.String()
		result["recipient_count"] = broadcast.RecipientCount
		result["segment"] = broadcast.Segment
		return nil
	})
	if err != nil {
		return nil, err
	}

	// This is a broadcast stub. A real production implementation should queue this work in a background job system
	// instead of performing bulk notification sends inside the request/response cycle.
	log.Printf("[BROADCAST STUB] Would send push/email/sms to %d users matching segment %s", len(targetIDs), req.Segment)

	return result, nil
}

func resolveBroadcastRecipientIDs(segment, specificUserID string) ([]uuid.UUID, error) {
	if segment == "specific_user" {
		if specificUserID == "" {
			return nil, errors.New("specific_user_id is required when segment is specific_user")
		}
		uid, err := uuid.Parse(specificUserID)
		if err != nil {
			return nil, errors.New("specific_user_id must be a valid UUID")
		}

		var user models.User
		if err := database.DB.Where("id = ? AND is_active = ?", uid, true).First(&user).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, errors.New("target user not found or suspended")
			}
			return nil, err
		}
		return []uuid.UUID{uid}, nil
	}

	query := database.DB.Model(&models.User{}).Select("id").Where("is_active = ?", true)
	if segment == "all_clients" {
		query = query.Where("role = ?", models.RoleClient)
	} else if segment == "all_cleaners" {
		query = query.Where("role = ?", models.RoleCleaner)
	} else if segment == "all_users" {
		query = query.Where("role IN ?", []models.Role{models.RoleClient, models.RoleCleaner})
	} else {
		return nil, errors.New("invalid broadcast segment")
	}

	var users []models.User
	if err := query.Find(&users).Error; err != nil {
		return nil, err
	}

	targetIDs := make([]uuid.UUID, 0, len(users))
	for _, user := range users {
		targetIDs = append(targetIDs, user.ID)
	}
	return targetIDs, nil
}

func parseUUID(id string) uuid.UUID {
	uid, _ := uuid.Parse(id)
	return uid
}

func ListAdminNotificationBroadcasts(segment string, page, limit int) ([]map[string]interface{}, map[string]interface{}, error) {
	if page < 1 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	query := database.DB.Table("notification_broadcasts nb").Select(
		"nb.id, nb.title, nb.body, nb.segment, nb.recipient_count, admin.full_name as sent_by_admin_name, nb.sent_at",
	).
		Joins("JOIN users admin ON admin.id = nb.sent_by_admin_id")

	if segment != "" {
		query = query.Where("nb.segment = ?", segment)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, nil, err
	}

	rows := make([]struct {
		ID              uuid.UUID
		Title           string
		Body            string
		Segment         string
		RecipientCount  int
		SentByAdminName string
		SentAt          time.Time
	}, 0)

	if err := query.Order("nb.sent_at desc").Offset((page - 1) * limit).Limit(limit).Scan(&rows).Error; err != nil {
		return nil, nil, err
	}

	items := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		items = append(items, map[string]interface{}{
			"id":                 row.ID,
			"title":              row.Title,
			"body":               row.Body,
			"segment":            row.Segment,
			"recipient_count":    row.RecipientCount,
			"sent_by_admin_name": row.SentByAdminName,
			"sent_at":            row.SentAt,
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
