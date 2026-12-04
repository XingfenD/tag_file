package config

import (
	"errors"
	"fmt"
	"log"
	"math"
	"strconv"

	"github.com/XingfenD/tag_file/internal/model"
	repoMigration "github.com/XingfenD/tag_file/internal/repository/migration"
	"gorm.io/gorm"
)

// MigrateDecimalToFixedPoint converts key's decimal value to an integer scaled
// by 10^shift exactly once. An absent row still records the marker; an
// unreadable value is kept as-is and recorded as migrated so the settings page,
// not the migration, decides what to do with it.
func (r *Repository) MigrateDecimalToFixedPoint(migrationID, key string, shift int, legacyApplied bool) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		applied, err := repoMigration.Applied(tx, migrationID)
		if err != nil {
			return fmt.Errorf("check migration marker: %w", err)
		}
		if applied {
			return nil
		}
		if legacyApplied {
			return repoMigration.Mark(tx, migrationID)
		}

		var cfg model.Config
		err = tx.Where("config_name = ?", key).First(&cfg).Error
		newValue := ""
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			// Fresh database: nothing to convert, but still record the marker.
		case err != nil:
			return fmt.Errorf("read %s row: %w", key, err)
		default:
			value, perr := strconv.ParseFloat(cfg.ConfigValue, 64)
			// The scaled value is what must fit int64: a finite 1e308 passes the
			// input check but overflows just below.
			scaled := math.Round(value * math.Pow(10, float64(shift)))
			if perr != nil || math.IsNaN(scaled) || math.IsInf(scaled, 0) ||
				scaled < math.MinInt64 || scaled >= math.MaxInt64 {
				log.Printf("[config] migration %s: %q is not a legacy decimal, keeping as-is", migrationID, cfg.ConfigValue)
			} else {
				newValue = strconv.FormatInt(int64(scaled), 10)
			}
		}

		if newValue != "" {
			if err := tx.Model(&model.Config{}).Where("config_name = ?", key).
				Update("config_value", newValue).Error; err != nil {
				return fmt.Errorf("write migration value %q for %s: %w", newValue, key, err)
			}
			log.Printf("[config] migration %s: %q → %q", migrationID, cfg.ConfigValue, newValue)
		}
		return repoMigration.Mark(tx, migrationID)
	})
}
