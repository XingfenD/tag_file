package ai

import (
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/XingfenD/tag_file/internal/model"
	"gorm.io/gorm"
)

// migrationFrameIntervalFixedPoint is the ledger ID of the one data migration:
// ai_frame_interval flips from decimal seconds ("1"=1s) to a fixed-point
// integer wire ("10"=1s, Shift=1). Idempotence comes ONLY from the ledger file,
// never from value inspection: even when there is nothing to convert, the ID
// must be recorded so a later startup never re-migrates the row the seed just
// wrote.
const migrationFrameIntervalFixedPoint = "ai_frame_interval_fixedpoint_v1"

// MigrateFrameIntervalStorage applies the one-time ai_frame_interval data
// migration. The ledger file (one applied ID per line) is the sole idempotence
// guard. The file-ledger design is mandated by spec §6 and is deliberately NOT
// transactional with the row: a fully-safe in-DB migration table committed
// atomically with the value would be the robust alternative, but the spec chose
// the file ledger for simplicity.
//
// Ordering is ledger-durable-before-apply: the ID is written and fsynced BEFORE
// the converted value, so the "converted row but no durable ledger record"
// failure that would re-run the migration and double-convert ("10"→"100") is
// impossible by construction. The residual window is the opposite direction —
// the ledger says applied but the row update has not landed (a crash or UPDATE
// failure between the two operations). On the next start the migration is
// skipped and the stale value stays:
//   - a non-integer wire (e.g. "0.5") fails the settings page's validation and
//     is flagged for the operator;
//   - an integer wire (e.g. the legacy "1") is silently read as 0.1 seconds by
//     shiftedIntSetting — a 10× drift, not a validation error, so it would need
//     a manual check rather than being auto-flagged.
//
// The write stays at the DB layer rather than routing through the config
// service's Set: that path runs validateKnown, which folds not-found into an
// error string and could reject an out-of-range legacy decimal after the ledger
// id is already appended, stranding the row unconverted. Migrate returns real
// errors (ledger read/write/fsync, DB read or update); app.Boot is the
// best-effort boundary — it logs the error and keeps starting rather than
// blocking on a migration.
func MigrateFrameIntervalStorage(db *gorm.DB, ledgerPath string) error {
	applied, err := readMigrationLedger(ledgerPath)
	if err != nil {
		// Cannot tell what already ran; touching the row here could double-convert.
		return fmt.Errorf("read migration ledger: %w", err)
	}
	if applied[migrationFrameIntervalFixedPoint] {
		return nil
	}

	// Compute the converted value before touching the ledger so a ledger write
	// failure aborts cleanly with the row untouched.
	var cfg model.Config
	err = db.Where("config_name = ?", KeyFrameInterval).First(&cfg).Error
	newValue := ""
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		// Fresh database: nothing to convert, but still record the ID below.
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

	if err := appendMigrationLedger(ledgerPath, migrationFrameIntervalFixedPoint); err != nil {
		return fmt.Errorf("append migration ledger: %w", err)
	}

	if newValue == "" {
		return nil // fresh DB or kept-as-is unreadable value: nothing to write
	}
	if err := db.Model(&model.Config{}).Where("config_name = ?", KeyFrameInterval).
		Update("config_value", newValue).Error; err != nil {
		return fmt.Errorf("write migration value %q for %s: %w", newValue, KeyFrameInterval, err)
	}
	log.Printf("[ai] migration %s: %q → %q", migrationFrameIntervalFixedPoint, cfg.ConfigValue, newValue)
	return nil
}

// readMigrationLedger returns the set of applied migration IDs. A missing ledger
// means nothing has run yet; any other read error is returned so the caller can
// bail out rather than risk re-applying a migration it cannot see.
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

func appendMigrationLedger(path string, id string) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.WriteString(id + "\n"); err != nil {
		return err
	}
	// fsync the ledger before the value write: a power-loss crash must never
	// leave the ledger append in the page cache while the SQLite row update is
	// already durable, or the next start would re-run the migration and convert
	// "10"→"100". Durable-ledger-before-apply is what makes the idempotence
	// guarantee one-directional.
	if err := f.Sync(); err != nil {
		return err
	}
	return nil
}
