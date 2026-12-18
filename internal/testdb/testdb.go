package testdb

import (
	"path/filepath"
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/pkg/storage"
	"gorm.io/gorm"
)

// New opens an isolated, fully migrated SQLite test database backed by a file
// under t.TempDir(), closed at cleanup; each call gets its own *gorm.DB so
// tests can run in parallel without sharing process state.
func New(t testing.TB) *gorm.DB {
	t.Helper()

	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := storage.Open(dbPath)
	if err != nil {
		t.Fatalf("testdb open: %v", err)
	}
	if err := model.Migrate(db); err != nil {
		t.Fatalf("testdb migrate: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		t.Cleanup(func() { sqlDB.Close() })
	}
	return db
}
