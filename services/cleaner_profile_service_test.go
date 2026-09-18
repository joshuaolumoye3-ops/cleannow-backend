package services

import (
	"testing"

	"github.com/cleaners/cleannow-backend/database"
	"github.com/cleaners/cleannow-backend/models"
	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestUpdateProfileStoresPhone(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("opening sqlite db: %v", err)
	}
	if err := db.AutoMigrate(&models.User{}, &models.CleanerProfile{}); err != nil {
		t.Fatalf("migrating schema: %v", err)
	}

	oldDB := database.DB
	database.DB = db
	t.Cleanup(func() {
		database.DB = oldDB
	})

	user := models.User{
		ID:       uuid.New(),
		Email:    "cleaner@example.com",
		FullName: "Jane",
		Phone:    "0800000000",
		Role:     models.RoleCleaner,
	}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("creating user: %v", err)
	}

	profile := models.CleanerProfile{UserID: user.ID}
	if err := db.Create(&profile).Error; err != nil {
		t.Fatalf("creating cleaner profile: %v", err)
	}

	fullName := "Jane Doe"
	phone := "+2348012345678"
	if err := UpdateProfile(user.ID, &fullName, nil, nil, nil, &phone); err != nil {
		t.Fatalf("updating profile: %v", err)
	}

	var updatedUser models.User
	if err := db.First(&updatedUser, "id = ?", user.ID).Error; err != nil {
		t.Fatalf("loading updated user: %v", err)
	}

	if updatedUser.FullName != fullName {
		t.Fatalf("expected full name %q, got %q", fullName, updatedUser.FullName)
	}
	if updatedUser.Phone != phone {
		t.Fatalf("expected phone %q, got %q", phone, updatedUser.Phone)
	}
}

func TestGetOwnProfileIncludesAddress(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("opening sqlite db: %v", err)
	}
	if err := db.AutoMigrate(&models.User{}, &models.CleanerProfile{}); err != nil {
		t.Fatalf("migrating schema: %v", err)
	}

	oldDB := database.DB
	database.DB = db
	t.Cleanup(func() {
		database.DB = oldDB
	})

	user := models.User{ID: uuid.New(), Email: "address@example.com", FullName: "Ada", Role: models.RoleCleaner}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("creating user: %v", err)
	}

	addressLine := "12 Example Street"
	profile := models.CleanerProfile{UserID: user.ID, BaseAddressLine: &addressLine, BaseLat: 6.5, BaseLng: 3.4}
	if err := db.Create(&profile).Error; err != nil {
		t.Fatalf("creating cleaner profile: %v", err)
	}

	out, err := GetOwnProfile(user.ID)
	if err != nil {
		t.Fatalf("getting own profile: %v", err)
	}

	address, ok := out["address"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected address object, got %T", out["address"])
	}
	if got := address["address_line1"]; got != "12 Example Street" {
		t.Fatalf("expected address line 1 %q, got %v", "12 Example Street", got)
	}
	if got := address["address_line2"]; got != "" {
		t.Fatalf("expected empty address line 2, got %v", got)
	}
	if got := address["city"]; got != "" {
		t.Fatalf("expected empty city, got %v", got)
	}
	if got := address["state"]; got != "" {
		t.Fatalf("expected empty state, got %v", got)
	}
	if got := address["postal_code"]; got != "" {
		t.Fatalf("expected empty postal code, got %v", got)
	}
	if got := address["lat"]; got != 6.5 {
		t.Fatalf("expected lat 6.5, got %v", got)
	}
	if got := address["lng"]; got != 3.4 {
		t.Fatalf("expected lng 3.4, got %v", got)
	}
}

func TestGetPublicProfileFallsBackToUserPhotoURL(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("opening sqlite db: %v", err)
	}
	if err := db.AutoMigrate(&models.User{}, &models.CleanerProfile{}); err != nil {
		t.Fatalf("migrating schema: %v", err)
	}

	oldDB := database.DB
	database.DB = db
	t.Cleanup(func() {
		database.DB = oldDB
	})

	user := models.User{
		ID:              uuid.New(),
		Email:           "photo@example.com",
		FullName:        "John Cleaner",
		ProfilePhotoURL: "https://cdn.example.com/cleaners/john.jpg",
		Role:            models.RoleCleaner,
	}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("creating user: %v", err)
	}

	profile := models.CleanerProfile{UserID: user.ID, Status: "approved"}
	if err := db.Create(&profile).Error; err != nil {
		t.Fatalf("creating cleaner profile: %v", err)
	}

	out, err := GetPublicProfile(user.ID)
	if err != nil {
		t.Fatalf("getting public profile: %v", err)
	}

	if got := out["profile_photo_url"]; got != user.ProfilePhotoURL {
		t.Fatalf("expected profile photo %q, got %#v", user.ProfilePhotoURL, got)
	}
}
