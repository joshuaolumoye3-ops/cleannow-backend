package database

import (
	"testing"

	"github.com/cleaners/cleannow-backend/models"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestMigrateModelHandlesExistingTable(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("opening sqlite db: %v", err)
	}

	if err := db.AutoMigrate(&models.User{}); err != nil {
		t.Fatalf("initial migration failed: %v", err)
	}

	if err := migrateModelWithDB(db, &models.User{}); err != nil {
		t.Fatalf("repeat migration should be idempotent: %v", err)
	}
}
