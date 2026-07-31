package routes

import (
	"github.com/cleaners/cleannow-backend/controllers"
	"github.com/cleaners/cleannow-backend/middleware"
	"github.com/cleaners/cleannow-backend/websocket"
	"github.com/gin-gonic/gin"
)

// RegisterChatRoutes registers booking-scoped chat REST endpoints, the chat list endpoint,
// and the WebSocket upgrade route.
func RegisterChatRoutes(apiGroup *gin.RouterGroup, engine *gin.Engine, hub *websocket.Hub) {
	controllers.SetChatHub(hub)

	chatGroup := apiGroup.Group("/chat")
	chatGroup.Use(middleware.AuthMiddleware()) // both client and cleaner can participate; booking membership is enforced in service layer
	{
		// Chat list (conversations) — must be registered before the :booking_id routes
		// so "conversations" is never mistaken for a booking_id path param.
		chatGroup.GET("/conversations", controllers.GetChatConversations)

		chatGroup.GET("/:booking_id/messages", controllers.GetChatMessages)
		chatGroup.POST("/:booking_id/messages", controllers.SendChatMessage)
		chatGroup.POST("/:booking_id/upload", controllers.UploadChatFile)
	}

	engine.GET("/ws/chat/:booking_id", func(c *gin.Context) {
		controllers.HandleWebSocketChat(c, hub)
	})
}
