package ai_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/ai"
	"github.com/XingfenD/tag_file/internal/testdb"
	"gorm.io/gorm"
)

// migrationFrameIntervalFixedPoint is the ledger ID recorded when the
// ai_frame_interval fixed-point data migration has been applied.
const migrationFrameIntervalFixedPoint = "ai_frame_interval_fixedpoint_v1"

func writeMigConfigRow(t *testing.T, db *gorm.DB, name, value string) {
	t.Helper()
	if err := db.Create(&model.Config{ConfigName: name, ConfigValue: value}).Error; err != nil {
		t.Fatalf("write config %s: %v", name, err)
	}
}

func readMigConfigValue(t *testing.T, db *gorm.DB, name string) string {
	t.Helper()
	var cfg model.Config
	if err := db.Where("config_name = ?", name).First(&cfg).Error; err != nil {
		t.Fatalf("read config %s: %v", name, err)
	}
	return cfg.ConfigValue
}

// ledgerIDs lists the migration IDs recorded in the ledger, missing file = none.
func ledgerIDs(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatalf("read ledger: %v", err)
	}
	var ids []string
	for _, line := range strings.Split(string(data), "\n") {
		if id := strings.TrimSpace(line); id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

// The ai_frame_interval wire flips from decimal seconds ("1"=1s) to fixed-point
// integer ("10"=1s, Shift=1). Idempotence comes ONLY from the ledger file, never
// from value inspection.
func TestMigrateFrameIntervalStorage(t *testing.T) {
	t.Run("legacy 1 becomes 10", func(t *testing.T) {
		db := testdb.New(t)
		ledger := filepath.Join(t.TempDir(), "config_migrations")
		writeMigConfigRow(t, db, "ai_frame_interval", "1")

		if err := ai.MigrateFrameIntervalStorage(db, ledger); err != nil {
			t.Fatalf("migrate: %v", err)
		}
		if got := readMigConfigValue(t, db, "ai_frame_interval"); got != "10" {
			t.Errorf("ai_frame_interval = %q, want %q", got, "10")
		}
		if ids := ledgerIDs(t, ledger); len(ids) != 1 || ids[0] != migrationFrameIntervalFixedPoint {
			t.Errorf("ledger = %v, want exactly [%s]", ids, migrationFrameIntervalFixedPoint)
		}
	})

	t.Run("legacy 0.5 becomes 5", func(t *testing.T) {
		db := testdb.New(t)
		ledger := filepath.Join(t.TempDir(), "config_migrations")
		writeMigConfigRow(t, db, "ai_frame_interval", "0.5")

		if err := ai.MigrateFrameIntervalStorage(db, ledger); err != nil {
			t.Fatalf("migrate: %v", err)
		}
		if got := readMigConfigValue(t, db, "ai_frame_interval"); got != "5" {
			t.Errorf("ai_frame_interval = %q, want %q", got, "5")
		}
	})

	t.Run("idempotent across reruns", func(t *testing.T) {
		db := testdb.New(t)
		ledger := filepath.Join(t.TempDir(), "config_migrations")
		writeMigConfigRow(t, db, "ai_frame_interval", "1")

		for i := 0; i < 2; i++ {
			if err := ai.MigrateFrameIntervalStorage(db, ledger); err != nil {
				t.Fatalf("migrate run %d: %v", i+1, err)
			}
		}
		if got := readMigConfigValue(t, db, "ai_frame_interval"); got != "10" {
			t.Errorf("after rerun ai_frame_interval = %q, want %q (no double conversion)", got, "10")
		}
		if ids := ledgerIDs(t, ledger); len(ids) != 1 {
			t.Errorf("ledger holds %d entries, want 1 (ledger is the idempotence guard)", len(ids))
		}
	})

	t.Run("unparseable value kept as-is", func(t *testing.T) {
		db := testdb.New(t)
		ledger := filepath.Join(t.TempDir(), "config_migrations")
		writeMigConfigRow(t, db, "ai_frame_interval", "abc")

		if err := ai.MigrateFrameIntervalStorage(db, ledger); err != nil {
			t.Fatalf("migrate: %v", err)
		}
		if got := readMigConfigValue(t, db, "ai_frame_interval"); got != "abc" {
			t.Errorf("ai_frame_interval = %q, want %q (unreadable values are kept)", got, "abc")
		}
		if ids := ledgerIDs(t, ledger); len(ids) != 1 || ids[0] != migrationFrameIntervalFixedPoint {
			t.Errorf("kept-as-is value must still record the ledger ID, got %v", ids)
		}
	})

	t.Run("fresh db records ledger and a seeded default survives reruns", func(t *testing.T) {
		db := testdb.New(t)
		ledger := filepath.Join(t.TempDir(), "config_migrations")

		if err := ai.MigrateFrameIntervalStorage(db, ledger); err != nil {
			t.Fatalf("migrate on fresh db: %v", err)
		}
		if ids := ledgerIDs(t, ledger); len(ids) != 1 {
			t.Fatalf("fresh db must still record %s, else the next startup re-migrates the seed, got %v", migrationFrameIntervalFixedPoint, ids)
		}

		// The seed writes the fixed-point default after the migration ran.
		writeMigConfigRow(t, db, "ai_frame_interval", "10")
		if err := ai.MigrateFrameIntervalStorage(db, ledger); err != nil {
			t.Fatalf("second migrate: %v", err)
		}
		if got := readMigConfigValue(t, db, "ai_frame_interval"); got != "10" {
			t.Errorf("seeded ai_frame_interval = %q, want %q (must NOT be re-migrated to 100)", got, "10")
		}
	})
}
