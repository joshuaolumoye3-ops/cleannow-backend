package websocket

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/cleaners/cleannow-backend/services"
	"github.com/gorilla/websocket"
	"gorm.io/gorm"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10
	maxMessageSize = 20000 // generous enough for attachment metadata payloads
)

// ServeWS upgrades a request to a WebSocket, registers the client, and starts pumps.
func ServeWS(hub *Hub, db *gorm.DB, bookingID string, userID string, userRole string, conn *websocket.Conn) {
	client := &Client{
		hub:       hub,
		conn:      conn,
		send:      make(chan []byte, 256),
		bookingID: bookingID,
		userID:    userID,
		role:      userRole,
	}

	client.hub.register <- client
	go client.writePump()
	client.readPump(db)
}

func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case message, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			writer, err := c.conn.NextWriter(websocket.TextMessage)
			if err != nil {
				return
			}
			writer.Write(message)

			if err := writer.Close(); err != nil {
				return
			}

		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// incomingWSMessage is what the client sends over the socket to post a new message.
// Attachments must already be uploaded via POST /chat/:booking_id/upload before being
// referenced here — the socket never accepts raw file bytes.
type incomingWSMessage struct {
	Content         string `json:"content"`
	MessageType     string `json:"message_type"`
	TaggedBookingID string `json:"tagged_booking_id"`
	FileURL         string `json:"file_url"`
	FileName        string `json:"file_name"`
	FileSize        int64  `json:"file_size"`
	FileMimeType    string `json:"file_mime_type"`
	// ClientTempID lets the sender's own UI reconcile its optimistic bubble with the
	// server-confirmed message once it comes back over the broadcast channel.
	ClientTempID string `json:"client_temp_id,omitempty"`
}

func (c *Client) readPump(db *gorm.DB) {
	defer func() {
		c.hub.unregister <- c
		close(c.send)
	}()

	c.conn.SetReadLimit(maxMessageSize)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, rawMsg, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
			}
			return
		}

		var incoming incomingWSMessage
		if err := json.Unmarshal(rawMsg, &incoming); err != nil {
			c.sendError("invalid message payload", "")
			continue
		}

		incoming.Content = strings.TrimSpace(incoming.Content)
		if incoming.MessageType == "" {
			incoming.MessageType = "text"
		}
		isAttachment := incoming.MessageType == "image" || incoming.MessageType == "file"

		if incoming.MessageType != "text" && incoming.MessageType != "image" && incoming.MessageType != "file" {
			c.sendError("invalid message_type", incoming.ClientTempID)
			continue
		}
		if !isAttachment && incoming.Content == "" {
			c.sendError("content must not be blank", incoming.ClientTempID)
			continue
		}
		if !isAttachment && len(incoming.Content) > 2000 {
			c.sendError("message must be 2000 characters or less", incoming.ClientTempID)
			continue
		}
		if isAttachment && strings.TrimSpace(incoming.FileURL) == "" {
			c.sendError("file_url is required for image/file messages", incoming.ClientTempID)
			continue
		}

		params := services.SaveMessageParams{
			BookingID:       c.bookingID,
			SenderID:        c.userID,
			SenderRole:      c.role,
			Content:         incoming.Content,
			MessageType:     incoming.MessageType,
			TaggedBookingID: incoming.TaggedBookingID,
		}
		if isAttachment {
			fileURL := incoming.FileURL
			fileName := incoming.FileName
			fileSize := incoming.FileSize
			fileMime := incoming.FileMimeType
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

		created, err := services.SaveMessage(params, db)
		if err != nil {
			c.sendError("failed to save message", incoming.ClientTempID)
			continue
		}

		payload, err := json.Marshal(struct {
			Event        string `json:"event"`
			ClientTempID string `json:"client_temp_id,omitempty"`
			*services.ChatMessageResponse
		}{
			Event:               "new_message",
			ClientTempID:        incoming.ClientTempID,
			ChatMessageResponse: created,
		})
		if err != nil {
			continue
		}

		c.hub.Broadcast(RoomMessage{BookingID: c.bookingID, Message: payload})
	}
}

func (c *Client) sendError(message, clientTempID string) {
	errorPayload, _ := json.Marshal(map[string]string{
		"event":          "error",
		"message":        message,
		"client_temp_id": clientTempID,
	})
	c.conn.SetWriteDeadline(time.Now().Add(writeWait))
	c.conn.WriteMessage(websocket.TextMessage, errorPayload)
}
