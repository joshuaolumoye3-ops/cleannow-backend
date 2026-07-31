package websocket

import (
	"log"

	ws "github.com/gorilla/websocket"
)

// RoomMessage is the payload broadcast to all active clients in a booking room.
type RoomMessage struct {
	BookingID string
	Message   []byte
}

// Client represents a single WebSocket subscriber.
// The send channel is owned by the writePump to avoid concurrent writes to conn.
type Client struct {
	hub       *Hub
	conn      *ws.Conn
	send      chan []byte
	bookingID string
	userID    string
	role      string
}

// Hub manages active WebSocket rooms for booking-scoped chat.
// It uses channels instead of mutexes to serialize room state updates and avoid lock contention.
type Hub struct {
	rooms      map[string]map[*Client]bool
	register   chan *Client
	unregister chan *Client
	broadcast  chan RoomMessage
}

func NewHub() *Hub {
	return &Hub{
		rooms:      make(map[string]map[*Client]bool),
		register:   make(chan *Client),
		unregister: make(chan *Client),
		broadcast:  make(chan RoomMessage),
	}
}

func (h *Hub) Run() {
	for {
		select {
		case client := <-h.register:
			room := h.rooms[client.bookingID]
			if room == nil {
				room = make(map[*Client]bool)
				h.rooms[client.bookingID] = room
			}
			room[client] = true

		case client := <-h.unregister:
			if room, ok := h.rooms[client.bookingID]; ok {
				if _, present := room[client]; present {
					delete(room, client)
					if len(room) == 0 {
						delete(h.rooms, client.bookingID)
					}
				}
			}

		case message := <-h.broadcast:
			room, ok := h.rooms[message.BookingID]
			if !ok {
				continue
			}
			for client := range room {
				select {
				case client.send <- message.Message:
				default:
					close(client.send)
					delete(room, client)
					log.Printf("[websocket] dropped dead client for booking=%s", message.BookingID)
				}
			}
			if len(room) == 0 {
				delete(h.rooms, message.BookingID)
			}
		}
	}
}

func (h *Hub) Broadcast(msg RoomMessage) {
	h.broadcast <- msg
}
