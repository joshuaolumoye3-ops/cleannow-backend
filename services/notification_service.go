package services

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var expoPushHTTPClient = &http.Client{Timeout: 8 * time.Second}

type DispatchParams struct {
	UserID    string                 `json:"user_id"`
	EventType string                 `json:"event_type"`
	Title     string                 `json:"title"`
	Body      string                 `json:"body"`
	Data      map[string]interface{} `json:"data"`
}

// DispatchNotification creates the in-app notification and dispatches optional push/email/sms stubs.
// This function is intentionally synchronous for easier debugging, but in production it should
// be queued or executed asynchronously so notification delivery does not block the main flow.
func DispatchNotification(params DispatchParams, db *gorm.DB) error {
	if db == nil {
		db = database.DB
	}

	userID, err := uuid.Parse(params.UserID)
	if err != nil {
		return err
	}

	payload := ""
	if len(params.Data) > 0 {
		raw, marshalErr := json.Marshal(params.Data)
		if marshalErr != nil {
			return fmt.Errorf("marshal notification data: %w", marshalErr)
		}
		payload = string(raw)
	}

	notification := &models.Notification{
		UserID:    userID,
		EventType: params.EventType,
		Title:     params.Title,
		Body:      params.Body,
		Data:      payload,
	}

	if err := db.Create(notification).Error; err != nil {
		return err
	}

	settings, err := FetchOrCreateNotificationSettings(params.UserID, db)
	if err != nil {
		log.Printf("[notification] failed to load settings for user=%s: %v", params.UserID, err)
		return nil
	}

	if settings.PushEnabled {
		if err := SendPushNotification(params.UserID, params.Title, params.Body, params.Data); err != nil {
			log.Printf("[notification] push delivery failed for user=%s: %v", params.UserID, err)
		}
	}
	if settings.EmailEnabled {
		SendEmailStub(params.UserID, params.Title, params.Body)
	}
	if settings.SMSEnabled {
		SendSMSStub(params.UserID, params.Title, params.Body)
	}

	return nil
}

func FetchOrCreateNotificationSettings(userID string, db *gorm.DB) (*models.NotificationSettings, error) {
	if db == nil {
		db = database.DB
	}

	uid, err := uuid.Parse(userID)
	if err != nil {
		return nil, err
	}

	defaults := models.NotificationSettings{
		UserID:            uid,
		PushEnabled:       true,
		EmailEnabled:      true,
		SMSEnabled:        true,
		PromotionsEnabled: true,
	}

	settingsConfig, err := FetchOrCreatePlatformSettings(db)
	if err == nil {
		defaults.PushEnabled = settingsConfig.DefaultPushEnabled
		defaults.EmailEnabled = settingsConfig.DefaultEmailEnabled
		defaults.SMSEnabled = settingsConfig.DefaultSMSEnabled
		defaults.PromotionsEnabled = settingsConfig.DefaultPromotionsEnabled
	} else {
		log.Printf("[notification] failed to load platform defaults: %v", err)
	}

	var settings models.NotificationSettings
	if err := db.Where("user_id = ?", uid).Attrs(defaults).FirstOrCreate(&settings).Error; err != nil {
		return nil, err
	}
	return &settings, nil
}

func RegisterExpoPushDevice(userID, token string, db *gorm.DB) error {
	if db == nil {
		db = database.DB
	}
	if !strings.HasPrefix(token, "ExponentPushToken[") && !strings.HasPrefix(token, "ExpoPushToken[") {
		return fmt.Errorf("invalid Expo push token")
	}
	if len(token) > 255 || !strings.HasSuffix(token, "]") {
		return fmt.Errorf("invalid Expo push token")
	}
	userUUID, err := uuid.Parse(userID)
	if err != nil {
		return err
	}
	var user models.User
	if err := db.First(&user, "id = ?", userUUID).Error; err != nil {
		return err
	}
	device := models.PushDevice{UserID: userUUID, Token: token, Provider: "expo", IsActive: true}
	return db.Where("token = ?", token).Assign(models.PushDevice{UserID: userUUID, IsActive: true, Provider: "expo"}).FirstOrCreate(&device).Error
}

func SendPushNotification(userID, title, body string, data map[string]interface{}) error {
	userUUID, err := uuid.Parse(userID)
	if err != nil {
		return err
	}
	var devices []models.PushDevice
	if err := database.DB.Where("user_id = ? AND provider = ? AND is_active = ?", userUUID, "expo", true).Find(&devices).Error; err != nil {
		return err
	}
	if len(devices) == 0 {
		return nil
	}

	messages := make([]map[string]interface{}, 0, len(devices))
	for _, device := range devices {
		messages = append(messages, map[string]interface{}{
			"to": device.Token, "title": title, "body": body, "data": data,
			"sound": "default", "priority": "high",
		})
	}
	var result struct {
		Data []struct {
			Status  string `json:"status"`
			Message string `json:"message"`
			Details struct {
				Error string `json:"error"`
			} `json:"details"`
		} `json:"data"`
	}
	for start := 0; start < len(messages); start += 100 {
		end := min(start+100, len(messages))
		payload, err := json.Marshal(messages[start:end])
		if err != nil {
			return fmt.Errorf("encoding Expo push payload: %w", err)
		}
		req, err := http.NewRequest(http.MethodPost, "https://exp.host/--/api/v2/push/send", bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		resp, err := expoPushHTTPClient.Do(req)
		if err != nil {
			return fmt.Errorf("calling Expo push service: %w", err)
		}
		responseBody, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if readErr != nil {
			return fmt.Errorf("reading Expo push response: %w", readErr)
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return fmt.Errorf("Expo push service returned status %d", resp.StatusCode)
		}
		result.Data = nil
		if err := json.Unmarshal(responseBody, &result); err != nil {
			return fmt.Errorf("decoding Expo push response: %w", err)
		}
		for i, ticket := range result.Data {
			if ticket.Status == "error" {
				deviceIndex := start + i
				if ticket.Details.Error == "DeviceNotRegistered" && deviceIndex < len(devices) {
					_ = database.DB.Model(&models.PushDevice{}).Where("id = ?", devices[deviceIndex].ID).Update("is_active", false).Error
				}
				return fmt.Errorf("Expo push ticket failed: %s", ticket.Message)
			}
		}
	}
	return nil
}

func SendEmailStub(userID, title, body string) {
	log.Printf("[EMAIL STUB] user=%s title=%q body=%q", userID, title, body)
}

func SendSMSStub(userID, title, body string) {
	log.Printf("[SMS STUB] user=%s title=%q body=%q", userID, title, body)
}

func GetNotifications(userID string, page, limit int, unreadOnly bool, category string, db *gorm.DB) ([]map[string]interface{}, map[string]interface{}, error) {
	if db == nil {
		db = database.DB
	}

	uid, err := uuid.Parse(userID)
	if err != nil {
		return nil, nil, err
	}

	if page < 1 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	query := db.Model(&models.Notification{}).Where("user_id = ?", uid)
	if unreadOnly {
		query = query.Where("is_read = ?", false)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, nil, err
	}

	var notifications []models.Notification
	if err := query.Order("created_at desc").Find(&notifications).Error; err != nil {
		return nil, nil, err
	}

	unreadCount, err := GetUnreadNotificationCount(userID, db)
	if err != nil {
		return nil, nil, err
	}

	filteredRows := make([]map[string]interface{}, 0, len(notifications))
	for _, n := range notifications {
		var data map[string]interface{}
		if n.Data != "" {
			_ = json.Unmarshal([]byte(n.Data), &data)
		}

		if category != "" && category != "all" {
			if !matchesNotificationCategory(data, n.EventType, n.Title, n.Body, category) {
				continue
			}
		}

		filteredRows = append(filteredRows, map[string]interface{}{
			"id":         n.ID.String(),
			"event_type": n.EventType,
			"title":      n.Title,
			"body":       n.Body,
			"data":       data,
			"is_read":    n.IsRead,
			"read_at":    n.ReadAt,
			"created_at": n.CreatedAt,
		})
	}

	filteredCount := int64(len(filteredRows))
	start := (page - 1) * limit
	if start < 0 {
		start = 0
	}
	if start >= len(filteredRows) {
		filteredRows = nil
	} else {
		end := start + limit
		if end > len(filteredRows) {
			end = len(filteredRows)
		}
		filteredRows = filteredRows[start:end]
	}

	meta := map[string]interface{}{
		"page":         page,
		"limit":        limit,
		"total_pages":  (filteredCount + int64(limit) - 1) / int64(limit),
		"unread_count": unreadCount,
	}
	if category == "" || category == "all" {
		meta["total"] = total
	} else {
		meta["total"] = filteredCount
	}

	return filteredRows, meta, nil
}

func matchesNotificationCategory(data map[string]interface{}, eventType, title, body, category string) bool {
	if data != nil {
		if cat, ok := data["category"].(string); ok && cat != "" {
			return strings.EqualFold(cat, category)
		}
	}

	text := fmt.Sprintf("%s %s %s", eventType, title, body)
	lower := strings.ToLower(text)
	switch category {
	case "payments":
		return strings.Contains(lower, "payment") || strings.Contains(lower, "payout") || strings.Contains(lower, "wallet") || strings.Contains(lower, "earn")
	case "updates":
		return strings.Contains(lower, "review") || strings.Contains(lower, "update") || strings.Contains(lower, "reminder") || strings.Contains(lower, "confirmed") || strings.Contains(lower, "assigned")
	case "jobs":
		return true
	default:
		return true
	}
}

func GetUnreadNotificationCount(userID string, db *gorm.DB) (int64, error) {
	if db == nil {
		db = database.DB
	}

	uid, err := uuid.Parse(userID)
	if err != nil {
		return 0, err
	}

	var count int64
	if err := db.Model(&models.Notification{}).
		Where("user_id = ? AND is_read = ?", uid, false).
		Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func MarkAllNotificationsRead(userID string, db *gorm.DB) (int64, error) {
	if db == nil {
		db = database.DB
	}

	uid, err := uuid.Parse(userID)
	if err != nil {
		return 0, err
	}

	res := db.Model(&models.Notification{}).
		Where("user_id = ? AND is_read = ?", uid, false).
		Updates(map[string]interface{}{"is_read": true, "read_at": time.Now()})
	if res.Error != nil {
		return 0, res.Error
	}
	return res.RowsAffected, nil
}

func MarkNotificationRead(userID, notificationID string, db *gorm.DB) error {
	if db == nil {
		db = database.DB
	}

	uid, err := uuid.Parse(userID)
	if err != nil {
		return err
	}
	nid, err := uuid.Parse(notificationID)
	if err != nil {
		return err
	}

	res := db.Model(&models.Notification{}).
		Where("id = ? AND user_id = ?", nid, uid).
		Updates(map[string]interface{}{"is_read": true, "read_at": time.Now()})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		var existing models.Notification
		if err := db.First(&existing, "id = ? AND user_id = ?", nid, uid).Error; err != nil {
			return err
		}
	}
	return nil
}

func UpdateNotificationSettings(userID string, req NotificationSettingsUpdateRequest, db *gorm.DB) (*models.NotificationSettings, error) {
	if db == nil {
		db = database.DB
	}

	settings, err := FetchOrCreateNotificationSettings(userID, db)
	if err != nil {
		return nil, err
	}

	updates := map[string]interface{}{}
	if req.PushEnabled != nil {
		updates["push_enabled"] = *req.PushEnabled
	}
	if req.EmailEnabled != nil {
		updates["email_enabled"] = *req.EmailEnabled
	}
	if req.SMSEnabled != nil {
		updates["sms_enabled"] = *req.SMSEnabled
	}
	if req.PromotionsEnabled != nil {
		updates["promotions_enabled"] = *req.PromotionsEnabled
	}

	if len(updates) > 0 {
		if err := db.Model(&settings).Updates(updates).Error; err != nil {
			return nil, err
		}
	}

	if err := db.First(&settings, "id = ?", settings.ID).Error; err != nil {
		return nil, err
	}
	return settings, nil
}

type NotificationSettingsUpdateRequest struct {
	PushEnabled       *bool `json:"push_enabled"`
	EmailEnabled      *bool `json:"email_enabled"`
	SMSEnabled        *bool `json:"sms_enabled"`
	PromotionsEnabled *bool `json:"promotions_enabled"`
}
