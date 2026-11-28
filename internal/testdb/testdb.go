package testdb

import (
	"path/filepath"
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/pkg/storage"
	"gorm.io/gorm"
)

// New opens an isolated, fully migrated SQLite database for one test. It never
// touches the pkg/storage global: each call returns its own *gorm.DB backed by a
// file under t.TempDir(), closed automatically at test cleanup. Services built
// on top of it hold their own db handle, so tests can run in parallel without
// sharing process state.
func New(t *testing.T) *gorm.DB {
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
