package controllers

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type notificationSettingsRequest struct {
	PushEnabled       *bool `json:"push_enabled"`
	EmailEnabled      *bool `json:"email_enabled"`
	SMSEnabled        *bool `json:"sms_enabled"`
	PromotionsEnabled *bool `json:"promotions_enabled"`
}

type registerPushTokenRequest struct {
	Token string `json:"token" binding:"required,min=20,max=255"`
}

func RegisterPushToken(c *gin.Context) {
	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Fail(c, http.StatusUnauthorized, "unauthorized", nil)
		return
	}
	var req registerPushTokenRequest
	if !bindJSON(c, &req) {
		return
	}
	if err := services.RegisterExpoPushDevice(userID.String(), req.Token, nil); err != nil {
		utils.BadRequest(c, err.Error(), nil)
		return
	}
	utils.Success(c, http.StatusOK, "push token registered", nil)
}

func GetNotifications(c *gin.Context) {
	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Fail(c, http.StatusUnauthorized, "unauthorized", nil)
		return
	}

	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil || page < 1 {
		utils.BadRequest(c, "page must be a positive integer", nil)
		return
	}

	limit, err := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if err != nil || limit < 1 {
		utils.BadRequest(c, "limit must be a positive integer", nil)
		return
	}

	unreadOnly := false
	if c.Query("unread_only") == "true" {
		unreadOnly = true
	}

	category := c.Query("category")
	notifications, meta, err := services.GetNotifications(userID.String(), page, limit, unreadOnly, category, nil)
	if err != nil {
		utils.Fail(c, http.StatusInternalServerError, "failed to load notifications", nil)
		return
	}

	utils.Success(c, http.StatusOK, "notifications retrieved", map[string]interface{}{
		"data": notifications,
		"meta": meta,
	})
}

func MarkAllNotificationsRead(c *gin.Context) {
	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Fail(c, http.StatusUnauthorized, "unauthorized", nil)
		return
	}

	count, err := services.MarkAllNotificationsRead(userID.String(), nil)
	if err != nil {
		utils.Fail(c, http.StatusInternalServerError, "failed to mark notifications read", nil)
		return
	}

	utils.Success(c, http.StatusOK, "notifications marked as read", map[string]interface{}{"updated_count": count})
}

func MarkNotificationRead(c *gin.Context) {
	notificationID := c.Param("id")
	if _, err := uuid.Parse(notificationID); err != nil {
		utils.BadRequest(c, "invalid notification id", nil)
		return
	}

	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Fail(c, http.StatusUnauthorized, "unauthorized", nil)
		return
	}

	if err := services.MarkNotificationRead(userID.String(), notificationID, nil); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			utils.Fail(c, http.StatusNotFound, "notification not found", nil)
			return
		}
		utils.Fail(c, http.StatusInternalServerError, "failed to mark notification read", nil)
		return
	}

	utils.Success(c, http.StatusOK, "notification marked as read", nil)
}

func UpdateNotificationSettings(c *gin.Context) {
	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Fail(c, http.StatusUnauthorized, "unauthorized", nil)
		return
	}

	var req notificationSettingsRequest
	if !bindJSON(c, &req) {
		return
	}

	settings, err := services.UpdateNotificationSettings(userID.String(), services.NotificationSettingsUpdateRequest{
		PushEnabled:       req.PushEnabled,
		EmailEnabled:      req.EmailEnabled,
		SMSEnabled:        req.SMSEnabled,
		PromotionsEnabled: req.PromotionsEnabled,
	}, nil)
	if err != nil {
		utils.Fail(c, http.StatusInternalServerError, "failed to update notification settings", nil)
		return
	}

	utils.Success(c, http.StatusOK, "notification settings updated", settings)
}
