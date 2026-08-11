package database

import (
	"log"

	"github.com/cleaners/cleannow-backend/config"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/cleaners/cleannow-backend/utils"
	"gorm.io/gorm"
)

// SeedServices inserts sample public services and extras if the services table is empty.
// This is a dev convenience helper and is guarded so it does not duplicate data on repeated runs.
func SeedServices(db *gorm.DB) {
	var count int64
	if err := db.Model(&models.Service{}).Count(&count).Error; err != nil {
		log.Printf("[seed] failed to count services: %v", err)
		return
	}
	if count > 0 {
		log.Println("[seed] services already exist, skipping seed")
		return
	}

	sampleServices := []models.Service{
		{
			Name:         "Apartment Cleaning",
			Description:  ptr("General apartment cleaning including sweeping, mopping, and dusting."),
			BasePrice:    15000,
			IconURL:      ptr("https://example.com/icons/apartment.png"),
			Category:     ptr("residential"),
			DisplayOrder: 1,
			Extras: []models.ServiceExtra{
				{Name: "Windows Cleaning", Price: 2500, DisplayOrder: 1},
				{Name: "Oven Cleaning", Price: 1800, DisplayOrder: 2},
			},
		},
		{
			Name:         "Deep Cleaning",
			Description:  ptr("Thorough deep cleaning for kitchens, bathrooms, and living areas."),
			BasePrice:    25000,
			IconURL:      ptr("https://example.com/icons/deep_cleaning.png"),
			Category:     ptr("residential"),
			DisplayOrder: 2,
			Extras: []models.ServiceExtra{
				{Name: "Carpet Shampoo", Price: 3200, DisplayOrder: 1},
				{Name: "Balcony Cleaning", Price: 1200, DisplayOrder: 2},
			},
		},
		{
			Name:         "Office Cleaning",
			Description:  ptr("Regular office cleaning for workspaces and meeting rooms."),
			BasePrice:    20000,
			IconURL:      ptr("https://example.com/icons/office.png"),
			Category:     ptr("commercial"),
			DisplayOrder: 3,
			Extras: []models.ServiceExtra{
				{Name: "Window Washing", Price: 2800, DisplayOrder: 1},
				{Name: "Desk Sanitization", Price: 1500, DisplayOrder: 2},
			},
		},
	}

	if err := db.Transaction(func(tx *gorm.DB) error {
		for _, svc := range sampleServices {
			if err := tx.Create(&svc).Error; err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		log.Printf("[seed] failed to insert sample services: %v", err)
		return
	}

	log.Println("[seed] inserted sample services and extras")
}

func SeedLegalContent(db *gorm.DB) {
	var count int64
	if err := db.Model(&models.LegalPage{}).Count(&count).Error; err != nil {
		log.Printf("[seed] failed to count legal pages: %v", err)
		return
	}
	if count > 0 {
		log.Println("[seed] legal pages already exist, skipping seed")
		return
	}

	pages := []models.LegalPage{
		{
			Slug:        "privacy-policy",
			Title:       "Privacy Policy",
			Content:     "# Privacy Policy\n\nYour privacy is important to us. We collect only the information needed to provide cleaning services and keep your account secure.",
			Version:     1,
			IsPublished: true,
		},
		{
			Slug:        "terms-and-conditions",
			Title:       "Terms and Conditions",
			Content:     "# Terms and Conditions\n\nBy using CleanNow, you agree to our service terms, cancellation policy, and payment rules.",
			Version:     1,
			IsPublished: true,
		},
		{
			Slug:        "impressum",
			Title:       "Impressum",
			Content:     "# Impressum\n\nCleanNow GmbH\n123 Example Street\nCity, Country\nContact: legal@cleannow.example.com",
			Version:     1,
			IsPublished: true,
		},
	}

	if err := db.Transaction(func(tx *gorm.DB) error {
		for _, page := range pages {
			if err := tx.Create(&page).Error; err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		log.Printf("[seed] failed to insert legal pages: %v", err)
		return
	}
	log.Println("[seed] inserted sample legal pages")
}

func SeedFAQEntries(db *gorm.DB) {
	var count int64
	if err := db.Model(&models.FAQ{}).Count(&count).Error; err != nil {
		log.Printf("[seed] failed to count faq entries: %v", err)
		return
	}
	if count > 0 {
		log.Println("[seed] faq entries already exist, skipping seed")
		return
	}

	faqs := []models.FAQ{
		{
			Question:     "How do I book a cleaner?",
			Answer:       "Select a service, choose a date and time, then confirm payment to book a cleaner.",
			Category:     "General",
			DisplayOrder: 1,
			IsPublished:  true,
		},
		{
			Question:     "Can I reschedule my booking?",
			Answer:       "Yes — if the booking has not yet started, you can modify or cancel it from the app.",
			Category:     "Booking",
			DisplayOrder: 1,
			IsPublished:  true,
		},
		{
			Question:     "What payment methods are accepted?",
			Answer:       "We accept supported payment cards and digital wallets configured in your account.",
			Category:     "Payment",
			DisplayOrder: 1,
			IsPublished:  true,
		},
		{
			Question:     "How do I rate my cleaner?",
			Answer:       "After your booking is completed, you can leave a rating and optional comment in the app.",
			Category:     "General",
			DisplayOrder: 2,
			IsPublished:  true,
		},
	}

	if err := db.Transaction(func(tx *gorm.DB) error {
		for _, faq := range faqs {
			if err := tx.Create(&faq).Error; err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		log.Printf("[seed] failed to insert faq entries: %v", err)
		return
	}
	log.Println("[seed] inserted sample faq entries")
}

func SeedSuperAdmin(db *gorm.DB) {
	var count int64
	if err := db.Model(&models.User{}).
		Where("role = ?", models.RoleAdmin).
		Count(&count).Error; err != nil {
		log.Printf("[seed] failed to count admin users: %v", err)
		return
	}
	if count > 0 {
		log.Println("[seed] admin user already exists, skipping bootstrap admin")
		return
	}

	if config.App.AdminBootstrapEmail == "" || config.App.AdminBootstrapPassword == "" {
		log.Println("[seed] ADMIN_BOOTSTRAP_EMAIL or ADMIN_BOOTSTRAP_PASSWORD not set, skipping bootstrap admin")
		return
	}

	hash, err := utils.HashPassword(config.App.AdminBootstrapPassword)
	if err != nil {
		log.Printf("[seed] failed to hash bootstrap admin password: %v", err)
		return
	}

	admin := &models.User{
		Email:         config.App.AdminBootstrapEmail,
		PasswordHash:  hash,
		FullName:      "Bootstrap Admin",
		Role:          models.RoleAdmin,
		Provider:      "local",
		EmailVerified: true,
		IsActive:      true,
	}

	if err := db.Create(admin).Error; err != nil {
		log.Printf("[seed] failed to create bootstrap admin: %v", err)
		return
	}

	log.Printf("Bootstrap admin created: %s — change this password immediately.", admin.Email)
}

func SeedDefaultCommissionRule(db *gorm.DB) {
	var count int64
	if err := db.Model(&models.CommissionRule{}).Where("cleaner_id IS NULL AND is_active = ?", true).Count(&count).Error; err != nil {
		log.Printf("[seed] failed to count default commission rules: %v", err)
		return
	}
	if count > 0 {
		log.Println("[seed] default commission rule already exists, skipping seed")
		return
	}

	defaultRule := &models.CommissionRule{
		Rate:     0.20,
		TierName: nil,
		IsActive: true,
	}

	if err := db.Create(defaultRule).Error; err != nil {
		log.Printf("[seed] failed to create default commission rule: %v", err)
		return
	}

	log.Println("[seed] created default commission rule")
}

func SeedPlatformSettings(db *gorm.DB) {
	var count int64
	if err := db.Model(&models.PlatformSettings{}).Count(&count).Error; err != nil {
		log.Printf("[seed] failed to count platform settings: %v", err)
		return
	}
	if count > 0 {
		log.Println("[seed] platform settings already exist, skipping seed")
		return
	}

	defaultSettings := &models.PlatformSettings{
		PlatformName:                  "CleanNow",
		SupportEmail:                  "support@cleannow.de",
		SupportPhone:                  "+49 821 45095341",
		Region:                        "Augsburg, Germany",
		Timezone:                      "Europe/Berlin",
		Currency:                      "EUR",
		ExpiryTimeMinutes:             15,
		MaxAdvanceDays:                60,
		MinLeadTimeHours:              2,
		AllowRecurring:                true,
		AllowSameDay:                  true,
		ExpressJobSurcharge:           true,
		ExpressJobSurchargeAmount:     "15.00",
		FreeCancellationWindowHours:   24,
		LateCancellationFeeAmount:     "20.00",
		FeeSplitCleanerPercent:        "75",
		FeeSplitPlatformPercent:       "25",
		WaiveFirstCancellation:        true,
		PayoutSchedule:                "Weekly (every Monday)",
		PayoutDelayHours:              24,
		MinPayoutThresholdAmount:      "10.00",
		AutoPayoutEnabled:             true,
		RequireReviewLargePayouts:     false,
		CancellationFullRefundHours:   24,
		CancellationLateFeePercent:    0.10,
		MatchingBatchSize:             5,
		BookingNotificationTTLMinutes: 10,
		PayoutAggregationWindowDays:   7,
		MinimumPayoutAmount:           0,
		DefaultPushEnabled:            true,
		DefaultEmailEnabled:           true,
		DefaultSMSEnabled:             true,
		DefaultPromotionsEnabled:      true,
	}

	if err := db.Create(defaultSettings).Error; err != nil {
		log.Printf("[seed] failed to create platform settings: %v", err)
		return
	}

	log.Println("[seed] created default platform settings")
}

func ptr[T any](v T) *T {
	return &v
}
