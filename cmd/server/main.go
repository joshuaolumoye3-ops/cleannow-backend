package main

import (
	"log"

	"github.com/cleaners/cleannow-backend/config"
	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/middleware"
	"github.com/cleaners/cleannow-backend/routes"
	"github.com/cleaners/cleannow-backend/services"
	"github.com/cleaners/cleannow-backend/websocket"
	"github.com/gin-gonic/gin"
)

func main() {
	// 1. Load config from .env
	config.Load()

	// 2. Connect to database
	database.Connect()

	// 3. Run migrations
	database.Migrate()

	// 3a. Seed public service catalog for development convenience (safe no-duplicate guard)
	database.SeedServices(database.DB)
	database.SeedLegalContent(database.DB)
	database.SeedFAQEntries(database.DB)
	database.SeedSuperAdmin(database.DB)
	database.SeedDefaultCommissionRule(database.DB)
	database.SeedPlatformSettings(database.DB)

	// 3b. Start background cron jobs (services/payout_scheduler.go,
	// services/booking_expiry_sweeper.go). Both are governed entirely by
	// platform settings and are safe no-ops when their respective settings
	// disable them (auto_payout_enabled=false, expiry_time_minutes<=0).
	services.StartPayoutScheduler(0)
	services.StartBookingExpirySweeper(0)
	services.StartRecurringAutoFundScheduler(0)
	services.StartUnassignedBookingReminderScheduler(0)

	// 4. Setup Gin router
	engine := gin.Default()
	engine.Use(middleware.CORSMiddleware())

	// 4a. Start the in-process chat Hub for booking rooms.
	// This is fine for a single server instance; horizontal scaling would require Redis pub/sub.
	hub := websocket.NewHub()
	go hub.Run()

	// 5. Register all routes
	routes.SetupRoutes(engine, hub)

	// 6. Start server
	log.Printf("[server] starting on 0.0.0.0:%s (env=%s)", config.App.Port, config.App.Env)
	if err := engine.Run("0.0.0.0:" + config.App.Port); err != nil {
		log.Fatalf("[server] failed to start: %v", err)
	}
}
