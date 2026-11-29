package ai

import (
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/XingfenD/tag_file/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// migrationFrameIntervalFixedPoint is the data_migrations ID of the one data
// migration: ai_frame_interval flips from decimal seconds ("1"=1s) to a
// fixed-point integer wire ("10"=1s, Shift=1). The marker is recorded even when
// there is nothing to convert.
const migrationFrameIntervalFixedPoint = "ai_frame_interval_fixedpoint_v1"

// MigrateFrameIntervalStorage applies the one-time ai_frame_interval data
// migration in a single transaction: the converted row and its data_migrations
// marker commit together, so a crash can neither double-convert "10"→"100" nor
// leave a converted row unrecorded.
//
// legacyLedgerPath is read only for compatibility with databases whose previous
// run used the external ledger file: when it already names this migration, the
// transaction only backfills the marker and never recomputes the value.
//
// The write stays at the DB layer rather than going through config.Service.Set:
// Set runs validateKnown, which could reject an out-of-range legacy decimal and
// abort the migration. Migrate returns real errors; app.Boot logs them and keeps
// starting.
func MigrateFrameIntervalStorage(db *gorm.DB, legacyLedgerPath string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		applied, err := migrationApplied(tx, migrationFrameIntervalFixedPoint)
		if err != nil {
			return fmt.Errorf("check migration marker: %w", err)
		}
		if applied {
			return nil
		}

		if legacyLedgerPath != "" {
			legacy, lerr := readMigrationLedger(legacyLedgerPath)
			if lerr != nil {
				return fmt.Errorf("read legacy migration ledger: %w", lerr)
			}
			if legacy[migrationFrameIntervalFixedPoint] {
				return recordMigration(tx, migrationFrameIntervalFixedPoint)
			}
		}

		var cfg model.Config
		err = tx.Where("config_name = ?", KeyFrameInterval).First(&cfg).Error
		newValue := ""
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			// Fresh database: nothing to convert, but still record the marker.
		case err != nil:
			return fmt.Errorf("read %s row: %w", KeyFrameInterval, err)
		default:
			value, perr := strconv.ParseFloat(cfg.ConfigValue, 64)
			if perr != nil {
				// Unreadable values are kept and handed to the settings page's
				// validation to flag, never silently rewritten.
				log.Printf("[ai] migration %s: %q is not a legacy decimal, keeping as-is", migrationFrameIntervalFixedPoint, cfg.ConfigValue)
			} else {
				scaled := int64(math.Round(value * math.Pow(10, float64(FrameIntervalShift))))
				newValue = strconv.FormatInt(scaled, 10)
			}
		}

		if newValue != "" {
			if err := tx.Model(&model.Config{}).Where("config_name = ?", KeyFrameInterval).
				Update("config_value", newValue).Error; err != nil {
				return fmt.Errorf("write migration value %q for %s: %w", newValue, KeyFrameInterval, err)
			}
			log.Printf("[ai] migration %s: %q → %q", migrationFrameIntervalFixedPoint, cfg.ConfigValue, newValue)
		}
		return recordMigration(tx, migrationFrameIntervalFixedPoint)
	})
}

func migrationApplied(db *gorm.DB, id string) (bool, error) {
	var count int64
	err := db.Model(&model.DataMigration{}).Where("id = ?", id).Count(&count).Error
	return count > 0, err
}

// recordMigration writes the applied marker. ON CONFLICT DO NOTHING keeps a
// concurrent boot that lost the race from failing after its value update landed.
func recordMigration(db *gorm.DB, id string) error {
	return db.Clauses(clause.OnConflict{DoNothing: true}).
		Create(&model.DataMigration{ID: id, AppliedAt: time.Now()}).Error
}

// readMigrationLedger returns the set of IDs an old external ledger recorded. A
// missing ledger means nothing has run; any other read error is returned so the
// caller can bail out rather than risk re-applying a migration it cannot see.
func readMigrationLedger(path string) (map[string]bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]bool{}, nil
		}
		return nil, err
	}
	applied := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		if id := strings.TrimSpace(line); id != "" {
			applied[id] = true
		}
	}
	return applied, nil
}
