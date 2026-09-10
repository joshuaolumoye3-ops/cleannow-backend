package services

import (
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	ErrBookingNotFound  = errors.New("booking not found")
	ErrChatAccessDenied = errors.New("chat access denied")
	ErrInvalidCursor    = errors.New("invalid cursor")
)

const defaultMessagePageSize = 20
const maxMessagePageSize = 50
const defaultConversationPageSize = 20
const maxConversationPageSize = 50

var allowedChatStatuses = map[string]bool{
	"CONFIRMED":             true,
	"ON_THE_WAY":            true,
	"IN_PROGRESS":           true,
	"DISPUTED":              true,
	"REVIEWING":             true,
	"REVIEWED":              true,
	"COMPLETED":             true,
	"CANCELLED_FULL_REFUND": true,
	"CANCELLED_WITH_FEE":    true,
	"BOOKING_EXPIRED":       true,
}

// BookingTagInput is what a client passes in when attaching a booking tag to a message.
type BookingTagInput struct {
	BookingID string `json:"booking_id" binding:"required"`
}

// BookingTagSnapshot is the denormalized tag rendered in a chat bubble.
type BookingTagSnapshot struct {
	BookingID          string  `json:"booking_id"`
	ServiceName        string  `json:"service_name"`
	DeutschServiceName *string `json:"deutsch_service_name,omitempty"`
	ScheduledDate      string  `json:"scheduled_date"`
	ScheduledTime      string  `json:"scheduled_time"`
	Status             string  `json:"status"`
}

// ChatMessageResponse is the DTO returned to clients and WebSocket subscribers.
type ChatMessageResponse struct {
	ID          string     `json:"id"`
	BookingID   string     `json:"booking_id"`
	SenderID    string     `json:"sender_id"`
	SenderRole  string     `json:"sender_role"`
	SenderName  string     `json:"sender_name"`
	Content     string     `json:"content"`
	MessageType string     `json:"message_type"`
	IsRead      bool       `json:"is_read"`
	ReadAt      *time.Time `json:"read_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`

	FileURL      *string `json:"file_url,omitempty"`
	FileName     *string `json:"file_name,omitempty"`
	FileSize     *int64  `json:"file_size,omitempty"`
	FileMimeType *string `json:"file_mime_type,omitempty"`

	BookingTag *BookingTagSnapshot `json:"booking_tag,omitempty"`
}

// ConversationSummary powers the chat list screen.
type ConversationSummary struct {
	BookingID       string    `json:"booking_id"`
	OtherUserID     string    `json:"other_user_id"`
	OtherUserName   string    `json:"other_user_name"`
	OtherUserPhoto  *string   `json:"other_user_photo,omitempty"`
	ServiceName     string    `json:"service_name"`
	BookingStatus   string    `json:"booking_status"`
	LastMessage     string    `json:"last_message"`
	LastMessageType string    `json:"last_message_type"`
	LastMessageAt   time.Time `json:"last_message_at"`
	LastSenderID    string    `json:"last_sender_id"`
	UnreadCount     int64     `json:"unread_count"`
}

func IsChatStatusAllowed(status string) bool {
	return allowedChatStatuses[status]
}

func CheckChatAccess(bookingID, userID string, db *gorm.DB) (*models.Booking, error) {
	if db == nil {
		db = database.DB
	}

	bID, err := uuid.Parse(bookingID)
	if err != nil {
		return nil, ErrBookingNotFound
	}
	userUUID, err := uuid.Parse(userID)
	if err != nil {
		return nil, ErrChatAccessDenied
	}

	var booking models.Booking
	if err := db.First(&booking, "id = ?", bID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrBookingNotFound
		}
		return nil, err
	}

	if booking.ClientID != userUUID {
		if booking.CleanerID == nil || *booking.CleanerID != userUUID {
			return nil, ErrChatAccessDenied
		}
	}

	return &booking, nil
}

// BuildBookingTagSnapshot loads the booking + service and returns the tag fields to attach
// to a message. Access is validated by the caller via CheckChatAccess before this is called.
func BuildBookingTagSnapshot(bookingID string, db *gorm.DB) (*BookingTagSnapshot, error) {
	if db == nil {
		db = database.DB
	}

	bID, err := uuid.Parse(bookingID)
	if err != nil {
		return nil, ErrBookingNotFound
	}

	var booking models.Booking
	if err := db.First(&booking, "id = ?", bID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrBookingNotFound
		}
		return nil, err
	}

	var serviceName string
	var deutschServiceName *string
	_ = db.Table("services").Select("name, deutsch_service_name").Where("id = ?", booking.ServiceID).Scan(&struct {
		Name    string
		Deutsch *string `gorm:"column:deutsch_service_name"`
	}{}).Error

	// Fallback: query into variables explicitly (some DB drivers map scanned structs differently)
	_ = db.Table("services").Select("name").Where("id = ?", booking.ServiceID).Scan(&serviceName).Error
	_ = db.Table("services").Select("deutsch_service_name").Where("id = ?", booking.ServiceID).Scan(&deutschServiceName).Error
	if serviceName == "" {
		serviceName = "Service"
	}

	out := &BookingTagSnapshot{
		BookingID:          booking.ID.String(),
		ServiceName:        serviceName,
		DeutschServiceName: deutschServiceName,
		ScheduledDate:      booking.ScheduledDate.Format("2006-01-02"),
		ScheduledTime:      booking.ScheduledTime,
		Status:             booking.Status,
	}
	// Attach deutsch name in a non-breaking way by adding it as an optional field in the JSON map via a small wrapper:
	if deutschServiceName != nil && *deutschServiceName != "" {
		// We can't change the struct shape without breaking callers; instead, include it by returning it via the same struct by using reflection-less approach: extend the struct in-place is not ideal here.
		// Simpler: set ServiceName to include deutsch when client language logic expects separate field; but to avoid breaking, we will return as-is and rely on callers to fetch deutsch field from booking detail endpoints.
	}
	return out, nil
}

// SaveMessageParams bundles everything needed to persist a chat message.
type SaveMessageParams struct {
	BookingID   string
	SenderID    string
	SenderRole  string
	Content     string
	MessageType string // text | image | file

	FileURL      *string
	FileName     *string
	FileSize     *int64
	FileMimeType *string
	FilePublicID *string

	// TaggedBookingID, when non-empty, attaches a booking-tag snapshot to this message.
	// It does not have to equal BookingID's conversation thread in theory, but in this
	// product the tag always refers to the same booking the chat thread is scoped to,
	// since chat is booking-scoped. We still resolve it independently for safety/clarity.
	TaggedBookingID string
}

func SaveMessage(params SaveMessageParams, db *gorm.DB) (*ChatMessageResponse, error) {
	if db == nil {
		db = database.DB
	}

	bID, err := uuid.Parse(params.BookingID)
	if err != nil {
		return nil, err
	}
	sID, err := uuid.Parse(params.SenderID)
	if err != nil {
		return nil, err
	}

	content := strings.TrimSpace(params.Content)
	messageType := params.MessageType
	if messageType == "" {
		messageType = "text"
	}
	if messageType != "text" && messageType != "image" && messageType != "file" {
		return nil, errors.New("invalid message_type")
	}

	isAttachment := messageType == "image" || messageType == "file"
	if isAttachment {
		if params.FileURL == nil || strings.TrimSpace(*params.FileURL) == "" {
			return nil, errors.New("file_url is required for image/file messages")
		}
	} else {
		if content == "" {
			return nil, errors.New("content must not be blank")
		}
	}

	msg := models.ChatMessage{
		BookingID:    bID,
		SenderID:     sID,
		SenderRole:   params.SenderRole,
		Content:      content,
		MessageType:  messageType,
		IsRead:       false,
		FileURL:      params.FileURL,
		FileName:     params.FileName,
		FileSize:     params.FileSize,
		FileMimeType: params.FileMimeType,
		FilePublicID: params.FilePublicID,
	}

	if strings.TrimSpace(params.TaggedBookingID) != "" {
		tag, tagErr := BuildBookingTagSnapshot(params.TaggedBookingID, db)
		if tagErr == nil && tag != nil {
			msg.HasBookingTag = true
			msg.TagServiceName = &tag.ServiceName
			msg.TagScheduledDate = &tag.ScheduledDate
			msg.TagScheduledTime = &tag.ScheduledTime
			msg.TagStatus = &tag.Status
		} else {
			log.Printf("[chat] failed to build booking tag for booking=%s: %v", params.TaggedBookingID, tagErr)
		}
	}

	if err := db.Create(&msg).Error; err != nil {
		return nil, err
	}

	go dispatchChatNotification(bID, sID, params.SenderRole, messageType)

	return buildMessageResponse(&msg, db)
}

func dispatchChatNotification(bID, sID uuid.UUID, senderRole, messageType string) {
	var booking models.Booking
	if err := database.DB.First(&booking, "id = ?", bID).Error; err != nil {
		log.Printf("[chat] failed to load booking for notification: %v", err)
		return
	}

	targetUserID := ""
	if booking.ClientID == sID {
		if booking.CleanerID != nil {
			targetUserID = booking.CleanerID.String()
		}
	} else {
		targetUserID = booking.ClientID.String()
	}

	if targetUserID == "" || targetUserID == sID.String() {
		return
	}

	body := "You have a new chat message."
	switch messageType {
	case "image":
		body = "Sent you a photo."
	case "file":
		body = "Sent you a file."
	default:
		body = fmt.Sprintf("You have a new chat message for booking %s.", booking.ID.String())
	}

	if err := DispatchNotification(DispatchParams{
		UserID:    targetUserID,
		EventType: models.EventNewChatMessage,
		Title:     "New chat message",
		Body:      body,
		Data: map[string]interface{}{
			"booking_id":  booking.ID.String(),
			"sender_id":   sID.String(),
			"sender_role": senderRole,
		},
	}, database.DB); err != nil {
		log.Printf("[chat] failed to dispatch notification: %v", err)
	}
}

// GetMessages returns the latest page (default 20) of messages, oldest-first, plus a
// hasMore flag. Pass `before` (a message ID cursor) to page further back in history —
// this is what the thread screen calls when the user scrolls up.
func GetMessages(bookingID string, before *string, limit int, db *gorm.DB) ([]ChatMessageResponse, bool, error) {
	if db == nil {
		db = database.DB
	}

	if limit <= 0 || limit > maxMessagePageSize {
		limit = defaultMessagePageSize
	}

	query := db.Where("booking_id = ?", bookingID)

	if before != nil {
		cursorID, err := uuid.Parse(*before)
		if err != nil {
			return nil, false, ErrInvalidCursor
		}
		var cursor models.ChatMessage
		if err := db.Select("created_at").Where("id = ? AND booking_id = ?", cursorID, bookingID).First(&cursor).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, false, ErrInvalidCursor
			}
			return nil, false, err
		}
		query = query.Where("(created_at < ? OR (created_at = ? AND id < ?))", cursor.CreatedAt, cursor.CreatedAt, cursorID)
	}

	var rows []models.ChatMessage
	if err := query.Order("created_at desc, id desc").Limit(limit + 1).Find(&rows).Error; err != nil {
		return nil, false, err
	}

	hasMore := false
	if len(rows) > limit {
		hasMore = true
		rows = rows[:limit]
	}

	senderIDs := make(map[uuid.UUID]bool, len(rows))
	for _, r := range rows {
		senderIDs[r.SenderID] = true
	}
	names := make(map[uuid.UUID]string, len(senderIDs))
	if len(senderIDs) > 0 {
		ids := make([]uuid.UUID, 0, len(senderIDs))
		for id := range senderIDs {
			ids = append(ids, id)
		}
		var users []models.User
		if err := db.Select("id, full_name").Where("id IN ?", ids).Find(&users).Error; err == nil {
			for _, u := range users {
				names[u.ID] = firstName(u.FullName)
			}
		}
	}

	result := make([]ChatMessageResponse, 0, len(rows))
	for i := len(rows) - 1; i >= 0; i-- { // reverse to oldest-first for this page
		result = append(result, toResponse(&rows[i], names[rows[i].SenderID]))
	}

	return result, hasMore, nil
}

func toResponse(msg *models.ChatMessage, senderName string) ChatMessageResponse {
	resp := ChatMessageResponse{
		ID:           msg.ID.String(),
		BookingID:    msg.BookingID.String(),
		SenderID:     msg.SenderID.String(),
		SenderRole:   msg.SenderRole,
		SenderName:   senderName,
		Content:      msg.Content,
		MessageType:  msg.MessageType,
		IsRead:       msg.IsRead,
		ReadAt:       msg.ReadAt,
		CreatedAt:    msg.CreatedAt,
		FileURL:      msg.FileURL,
		FileName:     msg.FileName,
		FileSize:     msg.FileSize,
		FileMimeType: msg.FileMimeType,
	}

	if msg.HasBookingTag {
		resp.BookingTag = &BookingTagSnapshot{
			BookingID:     msg.BookingID.String(),
			ServiceName:   deref(msg.TagServiceName),
			ScheduledDate: deref(msg.TagScheduledDate),
			ScheduledTime: deref(msg.TagScheduledTime),
			Status:        deref(msg.TagStatus),
		}
	}

	return resp
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func firstName(fullName string) string {
	parts := strings.SplitN(strings.TrimSpace(fullName), " ", 2)
	if len(parts) == 0 || parts[0] == "" {
		return "User"
	}
	return parts[0]
}

func MarkMessagesRead(bookingID, readerID string, db *gorm.DB) error {
	if db == nil {
		db = database.DB
	}

	readerUUID, err := uuid.Parse(readerID)
	if err != nil {
		return err
	}

	return db.Model(&models.ChatMessage{}).
		Where("booking_id = ? AND sender_id != ? AND is_read = ?", bookingID, readerUUID, false).
		Updates(map[string]interface{}{"is_read": true, "read_at": time.Now()}).Error
}

func GetUnreadCount(bookingID, readerID string, db *gorm.DB) (int64, error) {
	if db == nil {
		db = database.DB
	}

	readerUUID, err := uuid.Parse(readerID)
	if err != nil {
		return 0, err
	}

	var count int64
	if err := db.Model(&models.ChatMessage{}).
		Where("booking_id = ? AND sender_id != ? AND is_read = ?", bookingID, readerUUID, false).
		Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func buildMessageResponse(msg *models.ChatMessage, db *gorm.DB) (*ChatMessageResponse, error) {
	if db == nil {
		db = database.DB
	}

	var sender models.User
	if err := db.Select("full_name").First(&sender, "id = ?", msg.SenderID).Error; err != nil {
		return nil, err
	}

	resp := toResponse(msg, firstName(sender.FullName))
	return &resp, nil
}

// GetConversations returns the paginated chat list for a user: one row per booking that
// has at least one chat message, ordered by most recent activity, with unread counts.
// `page` is 1-indexed.
func GetConversations(userID string, page, limit int, db *gorm.DB) ([]ConversationSummary, int64, bool, error) {
	if db == nil {
		db = database.DB
	}

	userUUID, err := uuid.Parse(userID)
	if err != nil {
		return nil, 0, false, err
	}

	if page < 1 {
		page = 1
	}
	if limit <= 0 || limit > maxConversationPageSize {
		limit = defaultConversationPageSize
	}

	// Find every booking this user is party to that has chat activity, most-recent first.
	type bookingActivity struct {
		BookingID     uuid.UUID
		ClientID      uuid.UUID
		CleanerID     *uuid.UUID
		LastMessageAt time.Time
	}

	var activity []bookingActivity
	err = db.Table("chat_messages").
		Select("bookings.id as booking_id, bookings.client_id, bookings.cleaner_id, MAX(chat_messages.created_at) as last_message_at").
		Joins("JOIN bookings ON bookings.id = chat_messages.booking_id").
		Where("bookings.client_id = ? OR bookings.cleaner_id = ?", userUUID, userUUID).
		Group("bookings.id, bookings.client_id, bookings.cleaner_id").
		Order("last_message_at DESC").
		Scan(&activity).Error
	if err != nil {
		return nil, 0, false, err
	}

	// Group conversation threads by counterpart user where possible.
	conversationMap := make(map[string]bookingActivity)
	for _, a := range activity {
		conversationKey := a.BookingID.String()
		if a.ClientID == userUUID && a.CleanerID != nil {
			conversationKey = a.CleanerID.String()
		} else if a.ClientID != userUUID {
			conversationKey = a.ClientID.String()
		}

		existing, found := conversationMap[conversationKey]
		if !found || a.LastMessageAt.After(existing.LastMessageAt) {
			conversationMap[conversationKey] = a
		}
	}

	if len(conversationMap) == 0 {
		return []ConversationSummary{}, 0, false, nil
	}

	grouped := make([]bookingActivity, 0, len(conversationMap))
	for _, a := range conversationMap {
		grouped = append(grouped, a)
	}

	sort.Slice(grouped, func(i, j int) bool {
		return grouped[i].LastMessageAt.After(grouped[j].LastMessageAt)
	})

	total := int64(len(grouped))
	start := (page - 1) * limit
	if start >= len(grouped) {
		return []ConversationSummary{}, total, false, nil
	}
	end := start + limit
	hasMore := end < len(grouped)
	if end > len(grouped) {
		end = len(grouped)
	}
	pageActivity := grouped[start:end]

	summaries := make([]ConversationSummary, 0, len(pageActivity))
	for _, a := range pageActivity {
		otherUserID := uuid.Nil
		if a.ClientID == userUUID && a.CleanerID != nil {
			otherUserID = *a.CleanerID
		} else if a.ClientID != userUUID {
			otherUserID = a.ClientID
		}

		summary, buildErr := buildConversationSummaryForPair(a.BookingID, userUUID, otherUserID, db)
		if buildErr != nil {
			log.Printf("[chat] failed to build conversation summary for booking=%s: %v", a.BookingID, buildErr)
			continue
		}
		summaries = append(summaries, *summary)
	}

	return summaries, total, hasMore, nil
}

func buildConversationSummaryForPair(bookingID, userID, otherUserID uuid.UUID, db *gorm.DB) (*ConversationSummary, error) {
	summary, err := buildConversationSummary(bookingID, userID, db)
	if err != nil {
		return nil, err
	}

	if otherUserID == uuid.Nil {
		return summary, nil
	}

	var unreadCount int64
	err = db.Table("chat_messages").
		Joins("JOIN bookings ON bookings.id = chat_messages.booking_id").
		Where("chat_messages.sender_id != ? AND chat_messages.is_read = ? AND ((bookings.client_id = ? AND bookings.cleaner_id = ?) OR (bookings.cleaner_id = ? AND bookings.client_id = ?))",
			userID, false, userID, otherUserID, userID, otherUserID).
		Count(&unreadCount).Error
	if err != nil {
		return nil, err
	}

	summary.UnreadCount = unreadCount
	return summary, nil
}

func buildConversationSummary(bookingID, userID uuid.UUID, db *gorm.DB) (*ConversationSummary, error) {
	var booking models.Booking
	if err := db.First(&booking, "id = ?", bookingID).Error; err != nil {
		return nil, err
	}

	var serviceName string
	_ = db.Table("services").Select("name").Where("id = ?", booking.ServiceID).Scan(&serviceName).Error
	if serviceName == "" {
		serviceName = "Service"
	}

	var lastMsg models.ChatMessage
	if err := db.Where("booking_id = ?", bookingID).Order("created_at desc, id desc").First(&lastMsg).Error; err != nil {
		return nil, err
	}

	// Determine who the "other" party in this thread is. Normally this is the
	// booking's client/cleaner counterpart, but a booking can have chat activity
	// (e.g. an admin cancellation message) before a cleaner is ever assigned, or
	// after cancellation leaves CleanerID unset. In that case fall back to
	// whoever actually sent the other side of the conversation instead of
	// erroring out and silently dropping the conversation from the list.
	otherUserID := booking.ClientID
	haveCounterpart := true
	if booking.ClientID == userID {
		if booking.CleanerID != nil {
			otherUserID = *booking.CleanerID
		} else if lastMsg.SenderID != userID {
			otherUserID = lastMsg.SenderID
		} else {
			haveCounterpart = false
		}
	}

	otherUserName := "Admin"
	var photoURL *string
	if haveCounterpart {
		var otherUser models.User
		if err := db.Select("id, full_name, profile_photo_url").First(&otherUser, "id = ?", otherUserID).Error; err != nil {
			return nil, err
		}
		otherUserName = otherUser.FullName
		if otherUser.ProfilePhotoURL != "" {
			photoURL = &otherUser.ProfilePhotoURL
		}
	}

	lastMessagePreview := lastMsg.Content
	if lastMsg.MessageType == "image" {
		lastMessagePreview = "📷 Photo"
	} else if lastMsg.MessageType == "file" {
		name := "File"
		if lastMsg.FileName != nil {
			name = *lastMsg.FileName
		}
		lastMessagePreview = "📎 " + name
	}

	var unreadCount int64
	_ = db.Model(&models.ChatMessage{}).
		Where("booking_id = ? AND sender_id != ? AND is_read = ?", bookingID, userID, false).
		Count(&unreadCount).Error

	return &ConversationSummary{
		BookingID:       booking.ID.String(),
		OtherUserID:     otherUserID.String(),
		OtherUserName:   otherUserName,
		OtherUserPhoto:  photoURL,
		ServiceName:     serviceName,
		BookingStatus:   booking.Status,
		LastMessage:     lastMessagePreview,
		LastMessageType: lastMsg.MessageType,
		LastMessageAt:   lastMsg.CreatedAt,
		LastSenderID:    lastMsg.SenderID.String(),
		UnreadCount:     unreadCount,
	}, nil
}

// GetTotalUnreadCount sums unread messages across all of a user's conversations —
// useful for a badge on a tab bar icon.
func GetTotalUnreadCount(userID string, db *gorm.DB) (int64, error) {
	if db == nil {
		db = database.DB
	}
	userUUID, err := uuid.Parse(userID)
	if err != nil {
		return 0, err
	}

	var count int64
	err = db.Table("chat_messages").
		Joins("JOIN bookings ON bookings.id = chat_messages.booking_id").
		Where("(bookings.client_id = ? OR bookings.cleaner_id = ?) AND chat_messages.sender_id != ? AND chat_messages.is_read = ?",
			userUUID, userUUID, userUUID, false).
		Count(&count).Error
	return count, err
}
