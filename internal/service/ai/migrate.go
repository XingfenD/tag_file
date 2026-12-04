package ai

import (
	"fmt"
	"os"
	"strings"

	configSvc "github.com/XingfenD/tag_file/internal/service/config"
)

// migrationFrameIntervalFixedPoint is the data_migrations ID of the one data
// migration: ai_frame_interval flips from decimal seconds ("1"=1s) to a
// fixed-point integer wire ("10"=1s, Shift=1). The marker is recorded even when
// there is nothing to convert.
const migrationFrameIntervalFixedPoint = "ai_frame_interval_fixedpoint_v1"

// MigrateFrameIntervalStorage applies the one-time ai_frame_interval data
// migration through the config service. The converted row and its
// data_migrations marker commit together, so a crash can neither double-convert
// "10"→"100" nor leave a converted row unrecorded.
//
// legacyLedgerPath is read only for compatibility with databases whose previous
// run used the external ledger file: when it already names this migration, the
// transaction only backfills the marker and never recomputes the value.
//
// The write stays at the repository layer rather than going through
// config.Service.Set: Set runs validateKnown, which could reject an out-of-range
// legacy decimal and abort the migration. Migrate returns real errors;
// app.Boot logs them and keeps starting.
func MigrateFrameIntervalStorage(configSvc *configSvc.Service, legacyLedgerPath string) error {
	legacyApplied := false
	if legacyLedgerPath != "" {
		legacy, err := readMigrationLedger(legacyLedgerPath)
		if err != nil {
			return fmt.Errorf("read legacy migration ledger: %w", err)
		}
		legacyApplied = legacy[migrationFrameIntervalFixedPoint]
	}
	return configSvc.MigrateDecimalToFixedPoint(
		migrationFrameIntervalFixedPoint, KeyFrameInterval, FrameIntervalShift, legacyApplied)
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
