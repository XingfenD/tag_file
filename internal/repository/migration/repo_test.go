package migration_test

import (
	"testing"

	"github.com/XingfenD/tag_file/internal/repository/migration"
	"github.com/XingfenD/tag_file/internal/testdb"
	"gorm.io/gorm"
)

func TestAppliedAndMark(t *testing.T) {
	db := testdb.New(t)
	const id = "test_migration_v1"

	err := db.Transaction(func(tx *gorm.DB) error {
		applied, err := migration.Applied(tx, id)
		if err != nil {
			return err
		}
		if applied {
			t.Fatalf("Applied(%q) = true before Mark", id)
		}

		if err := migration.Mark(tx, id); err != nil {
			return err
		}
		applied, err = migration.Applied(tx, id)
		if err != nil {
			return err
		}
		if !applied {
			t.Fatalf("Applied(%q) = false after Mark", id)
		}

		// A second writer may record the same marker concurrently; it must be a no-op.
		return migration.Mark(tx, id)
	})
	if err != nil {
		t.Fatalf("migration marker round-trip: %v", err)
	}
}
