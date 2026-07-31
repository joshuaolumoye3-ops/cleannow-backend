package controllers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/cleaners/cleannow-backend/config"
	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/utils"
	"github.com/cleaners/cleannow-backend/websocket"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	ws "github.com/gorilla/websocket"
)

var chatHub *websocket.Hub

func SetChatHub(hub *websocket.Hub) {
	chatHub = hub
}

type sendMessageRequest struct {
	Content         string `json:"content" binding:"omitempty,max=2000"`
	MessageType     string `json:"message_type" binding:"omitempty,oneof=text image file"`
	TaggedBookingID string `json:"tagged_booking_id" binding:"omitempty,uuid4"`

	// For image/file messages the client uploads first via /chat/:booking_id/upload,
	// then sends the message referencing the returned file metadata.
	FileURL      string `json:"file_url"`
	FileName     string `json:"file_name"`
	FileSize     int64  `json:"file_size"`
	FileMimeType string `json:"file_mime_type"`
}

// GetChatMessages returns booking-scoped chat history and marks incoming messages as read.
// Default page size is 20. Pass ?before=<message_id> to load older messages (infinite scroll up).
func GetChatMessages(c *gin.Context) {
	bookingID := c.Param("booking_id")
	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Fail(c, http.StatusUnauthorized, "unauthorized", nil)
		return
	}

	beforeParam := strings.TrimSpace(c.Query("before"))
	var before *string
	if beforeParam != "" {
		_, err := uuid.Parse(beforeParam)
		if err != nil {
			utils.BadRequest(c, "invalid cursor", nil)
			return
		}
		before = &beforeParam
	}

	limit := 20
	if l := strings.TrimSpace(c.Query("limit")); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil {
			limit = parsed
		}
	}

	booking, err := services.CheckChatAccess(bookingID, userID.String(), nil)
	if err != nil {
		if err == services.ErrBookingNotFound || err == services.ErrChatAccessDenied {
			utils.Fail(c, http.StatusForbidden, "chat access denied", nil)
			return
		}
		utils.Fail(c, http.StatusInternalServerError, "failed to validate chat access", nil)
		return
	}

	if !services.IsChatStatusAllowed(booking.Status) {
		utils.Fail(c, http.StatusUnprocessableEntity, "Chat is not available for this booking at its current stage", nil)
		return
	}

	unreadCount, err := services.GetUnreadCount(bookingID, userID.String(), nil)
	if err != nil {
		utils.Fail(c, http.StatusInternalServerError, "failed to compute unread count", nil)
		return
	}

	messages, hasMore, err := services.GetMessages(bookingID, before, limit, nil)
	if err != nil {
		if err == services.ErrInvalidCursor {
			utils.BadRequest(c, "invalid cursor", nil)
			return
		}
		utils.Fail(c, http.StatusInternalServerError, "failed to load messages", nil)
		return
	}

	// Only mark-as-read on the initial page load (no cursor), not on backward pagination,
	// so scrolling into old history doesn't churn read receipts unexpectedly.
	if before == nil {
		if err := services.MarkMessagesRead(bookingID, userID.String(), nil); err != nil {
			utils.Fail(c, http.StatusInternalServerError, "failed to mark messages as read", nil)
			return
		}
		unreadCount = 0
	}

	nextCursor := ""
	if len(messages) > 0 {
		nextCursor = messages[0].ID
	}

	utils.Success(c, http.StatusOK, "messages retrieved", map[string]interface{}{
		"messages":     messages,
		"has_more":     hasMore,
		"next_cursor":  nextCursor,
		"unread_count": unreadCount,
	})
}

// SendChatMessage persists a chat message (optionally tagged to a booking, optionally an
// image/file already uploaded via UploadChatAttachment) and broadcasts it over WebSocket.
func SendChatMessage(c *gin.Context) {
	bookingID := c.Param("booking_id")
	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Fail(c, http.StatusUnauthorized, "unauthorized", nil)
		return
	}

	var req sendMessageRequest
	if !bindJSON(c, &req) {
		return
	}

	req.Content = strings.TrimSpace(req.Content)
	if req.MessageType == "" {
		req.MessageType = "text"
	}
	isAttachment := req.MessageType == "image" || req.MessageType == "file"

	if !isAttachment && req.Content == "" {
		utils.BadRequest(c, "content must not be blank", nil)
		return
	}
	if isAttachment && strings.TrimSpace(req.FileURL) == "" {
		utils.BadRequest(c, "file_url is required for image/file messages", nil)
		return
	}

	booking, err := services.CheckChatAccess(bookingID, userID.String(), nil)
	if err != nil {
		if err == services.ErrBookingNotFound || err == services.ErrChatAccessDenied {
			utils.Fail(c, http.StatusForbidden, "chat access denied", nil)
			return
		}
		utils.Fail(c, http.StatusInternalServerError, "failed to validate chat access", nil)
		return
	}

	if !services.IsChatStatusAllowed(booking.Status) {
		utils.Fail(c, http.StatusUnprocessableEntity, "Chat is not available for this booking at its current stage", nil)
		return
	}

	roleInterface, ok := c.Get("role")
	if !ok {
		utils.Fail(c, http.StatusUnauthorized, "unauthorized", nil)
		return
	}
	role, ok := roleInterface.(string)
	if !ok {
		utils.Fail(c, http.StatusUnauthorized, "unauthorized", nil)
		return
	}

	params := services.SaveMessageParams{
		BookingID:       bookingID,
		SenderID:        userID.String(),
		SenderRole:      role,
		Content:         req.Content,
		MessageType:     req.MessageType,
		TaggedBookingID: req.TaggedBookingID,
	}

	if isAttachment {
		fileURL := req.FileURL
		fileName := req.FileName
		fileSize := req.FileSize
		fileMime := req.FileMimeType
		params.FileURL = &fileURL
		if fileName != "" {
			params.FileName = &fileName
		}
		if fileSize > 0 {
			params.FileSize = &fileSize
		}
		if fileMime != "" {
			params.FileMimeType = &fileMime
		}
	}

	message, err := services.SaveMessage(params, nil)
	if err != nil {
		utils.Fail(c, http.StatusInternalServerError, "failed to save message", nil)
		return
	}

	broadcastNewMessage(bookingID, message)

	utils.Success(c, http.StatusCreated, "message sent", message)
}

// UploadChatFile uploads an image/file straight to Cloudinary for a booking's chat and
// returns the metadata the client should include in the subsequent SendChatMessage call.
// Nothing is ever written to local/server disk for persistence.
func UploadChatFile(c *gin.Context) {
	bookingID := c.Param("booking_id")
	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Fail(c, http.StatusUnauthorized, "unauthorized", nil)
		return
	}

	booking, err := services.CheckChatAccess(bookingID, userID.String(), nil)
	if err != nil {
		if err == services.ErrBookingNotFound || err == services.ErrChatAccessDenied {
			utils.Fail(c, http.StatusForbidden, "chat access denied", nil)
			return
		}
		utils.Fail(c, http.StatusInternalServerError, "failed to validate chat access", nil)
		return
	}
	if !services.IsChatStatusAllowed(booking.Status) {
		utils.Fail(c, http.StatusUnprocessableEntity, "Chat is not available for this booking at its current stage", nil)
		return
	}

	fileHeader, err := c.FormFile("file")
	if err != nil {
		utils.BadRequest(c, "file is required", nil)
		return
	}

	settings, err := services.FetchOrCreatePlatformSettingsModel(nil)
	if err != nil {
		utils.Fail(c, http.StatusInternalServerError, "failed to load platform settings", nil)
		return
	}

	result, err := utils.UploadChatAttachment(fileHeader, bookingID, settings)
	if err != nil {
		utils.Fail(c, http.StatusBadRequest, err.Error(), nil)
		return
	}

	messageType := "file"
	if result.IsImage {
		messageType = "image"
	}

	utils.Success(c, http.StatusOK, "file uploaded", map[string]interface{}{
		"file_url":       result.SecureURL,
		"file_name":      result.FileName,
		"file_size":      result.FileSize,
		"file_mime_type": result.MimeType,
		"message_type":   messageType,
	})
}

// GetChatConversations returns the current user's chat list (booking-scoped threads),
// most recently active first, paginated, with per-thread unread counts.
func GetChatConversations(c *gin.Context) {
	userID, err := getUserIDFromContext(c)
	if err != nil {
		utils.Fail(c, http.StatusUnauthorized, "unauthorized", nil)
		return
	}

	page := 1
	if p := strings.TrimSpace(c.Query("page")); p != "" {
		if parsed, err := strconv.Atoi(p); err == nil && parsed > 0 {
			page = parsed
		}
	}
	limit := 20
	if l := strings.TrimSpace(c.Query("limit")); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil {
			limit = parsed
		}
	}

	conversations, total, hasMore, err := services.GetConversations(userID.String(), page, limit, nil)
	if err != nil {
		utils.Fail(c, http.StatusInternalServerError, "failed to load conversations", nil)
		return
	}

	totalUnread, err := services.GetTotalUnreadCount(userID.String(), nil)
	if err != nil {
		totalUnread = 0
	}

	utils.Success(c, http.StatusOK, "conversations retrieved", map[string]interface{}{
		"conversations": conversations,
		"page":          page,
		"limit":         limit,
		"total":         total,
		"has_more":      hasMore,
		"total_unread":  totalUnread,
	})
}

func broadcastNewMessage(bookingID string, message *services.ChatMessageResponse) {
	if chatHub == nil {
		return
	}
	payload, err := json.Marshal(struct {
		Event string `json:"event"`
		*services.ChatMessageResponse
	}{
		Event:               "new_message",
		ChatMessageResponse: message,
	})
	if err == nil {
		chatHub.Broadcast(websocket.RoomMessage{BookingID: bookingID, Message: payload})
	}
}

// HandleWebSocketChat upgrades the connection to a WebSocket and starts the booking-specific chat client.
func HandleWebSocketChat(c *gin.Context, hub *websocket.Hub) {
	token := strings.TrimSpace(c.Query("token"))
	if token == "" {
		utils.Fail(c, http.StatusUnauthorized, "missing token", nil)
		return
	}

	claims, err := services.ParseAccessToken(token, config.App.JWTAccessSecret)
	if err != nil {
		utils.Fail(c, http.StatusUnauthorized, "invalid or expired token", nil)
		return
	}

	bookingID := c.Param("booking_id")
	booking, err := services.CheckChatAccess(bookingID, claims.UserID, nil)
	if err != nil {
		utils.Fail(c, http.StatusForbidden, "chat access denied", nil)
		return
	}

	if !services.IsChatStatusAllowed(booking.Status) {
		utils.Fail(c, http.StatusUnprocessableEntity, "Chat is not available for this booking at its current stage", nil)
		return
	}

	upgrader := ws.Upgrader{
		CheckOrigin: func(r *http.Request) bool {
			return true // In production restrict allowed origins to known app hosts.
		},
	}

	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}

	websocket.ServeWS(hub, database.DB, bookingID, claims.UserID, claims.Role, conn)
}
