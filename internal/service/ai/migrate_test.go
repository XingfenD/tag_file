package ai_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	repoConfig "github.com/XingfenD/tag_file/internal/repository/config"
	"github.com/XingfenD/tag_file/internal/service/ai"
	configSvc "github.com/XingfenD/tag_file/internal/service/config"
	"github.com/XingfenD/tag_file/internal/testdb"
	"github.com/XingfenD/tag_file/pkg/configschema"
	"gorm.io/gorm"
)

// migrationFrameIntervalFixedPoint is the data_migrations ID recorded when the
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

// migrationApplied reports whether the DB marker for id exists.
func migrationApplied(t *testing.T, db *gorm.DB) bool {
	t.Helper()
	var n int64
	if err := db.Model(&model.DataMigration{}).Where("id = ?", migrationFrameIntervalFixedPoint).Count(&n).Error; err != nil {
		t.Fatalf("count migration marker: %v", err)
	}
	return n == 1
}

func migrateFrameInterval(t *testing.T, db *gorm.DB, ledgerPath string) error {
	t.Helper()
	cfgSvc := configSvc.NewService(
		repoConfig.NewRepository(db), configschema.NewRegistry(ai.ConfigBlock()))
	return ai.MigrateFrameIntervalStorage(cfgSvc, ledgerPath)
}

// The ai_frame_interval wire flips from decimal seconds ("1"=1s) to fixed-point
// integer ("10"=1s, Shift=1). Idempotence comes from the data_migrations row,
// committed in the same transaction as the converted value.
func TestMigrateFrameIntervalStorage(t *testing.T) {
	t.Run("legacy 1 becomes 10", func(t *testing.T) {
		db := testdb.New(t)
		writeMigConfigRow(t, db, "ai_frame_interval", "1")

		if err := migrateFrameInterval(t, db, ""); err != nil {
			t.Fatalf("migrate: %v", err)
		}
		if got := readMigConfigValue(t, db, "ai_frame_interval"); got != "10" {
			t.Errorf("ai_frame_interval = %q, want %q", got, "10")
		}
		if !migrationApplied(t, db) {
			t.Error("migration marker missing after conversion")
		}
	})

	t.Run("legacy 0.5 becomes 5", func(t *testing.T) {
		db := testdb.New(t)
		writeMigConfigRow(t, db, "ai_frame_interval", "0.5")

		if err := migrateFrameInterval(t, db, ""); err != nil {
			t.Fatalf("migrate: %v", err)
		}
		if got := readMigConfigValue(t, db, "ai_frame_interval"); got != "5" {
			t.Errorf("ai_frame_interval = %q, want %q", got, "5")
		}
	})

	t.Run("idempotent across reruns", func(t *testing.T) {
		db := testdb.New(t)
		writeMigConfigRow(t, db, "ai_frame_interval", "1")

		for i := 0; i < 2; i++ {
			if err := migrateFrameInterval(t, db, ""); err != nil {
				t.Fatalf("migrate run %d: %v", i+1, err)
			}
		}
		if got := readMigConfigValue(t, db, "ai_frame_interval"); got != "10" {
			t.Errorf("after rerun ai_frame_interval = %q, want %q (no double conversion)", got, "10")
		}
		if !migrationApplied(t, db) {
			t.Error("migration marker missing after reruns")
		}
	})

	t.Run("unparseable value kept as-is", func(t *testing.T) {
		db := testdb.New(t)
		writeMigConfigRow(t, db, "ai_frame_interval", "abc")

		if err := migrateFrameInterval(t, db, ""); err != nil {
			t.Fatalf("migrate: %v", err)
		}
		if got := readMigConfigValue(t, db, "ai_frame_interval"); got != "abc" {
			t.Errorf("ai_frame_interval = %q, want %q (unreadable values are kept)", got, "abc")
		}
		if !migrationApplied(t, db) {
			t.Error("kept-as-is value must still record the marker")
		}
	})

	// ParseFloat accepts these, but the scaled value does not survive int64:
	// NaN/Inf are undefined conversions and 1e308 overflows after scaling.
	for _, raw := range []string{"NaN", "+Inf", "-Inf", "1e308"} {
		t.Run("unscalable "+raw+" kept as-is", func(t *testing.T) {
			db := testdb.New(t)
			writeMigConfigRow(t, db, "ai_frame_interval", raw)

			if err := migrateFrameInterval(t, db, ""); err != nil {
				t.Fatalf("migrate: %v", err)
			}
			if got := readMigConfigValue(t, db, "ai_frame_interval"); got != raw {
				t.Errorf("ai_frame_interval = %q, want %q (non-finite values are kept)", got, raw)
			}
		})
	}

	t.Run("fresh db records the marker and a seeded default survives reruns", func(t *testing.T) {
		db := testdb.New(t)

		if err := migrateFrameInterval(t, db, ""); err != nil {
			t.Fatalf("migrate on fresh db: %v", err)
		}
		if !migrationApplied(t, db) {
			t.Fatalf("fresh db must still record %s, else the next startup re-migrates the seed", migrationFrameIntervalFixedPoint)
		}

		// The seed writes the fixed-point default after the migration ran.
		writeMigConfigRow(t, db, "ai_frame_interval", "10")
		if err := migrateFrameInterval(t, db, ""); err != nil {
			t.Fatalf("second migrate: %v", err)
		}
		if got := readMigConfigValue(t, db, "ai_frame_interval"); got != "10" {
			t.Errorf("seeded ai_frame_interval = %q, want %q (must NOT be re-migrated to 100)", got, "10")
		}
	})

	t.Run("old external ledger already applied only backfills the marker", func(t *testing.T) {
		db := testdb.New(t)
		legacy := filepath.Join(t.TempDir(), "config_migrations")
		if err := os.WriteFile(legacy, []byte(migrationFrameIntervalFixedPoint+"\n"), 0644); err != nil {
			t.Fatalf("write legacy ledger: %v", err)
		}
		writeMigConfigRow(t, db, "ai_frame_interval", "1")

		if err := migrateFrameInterval(t, db, legacy); err != nil {
			t.Fatalf("migrate: %v", err)
		}
		if got := readMigConfigValue(t, db, "ai_frame_interval"); got != "1" {
			t.Errorf("ai_frame_interval = %q, want %q (legacy ledger says applied, no recompute)", got, "1")
		}
		if !migrationApplied(t, db) {
			t.Error("legacy ledger must be backfilled into data_migrations")
		}
	})
}
