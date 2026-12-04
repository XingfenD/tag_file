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

// MigrateFrameIntervalStorage 经 config service 执行一次性的 ai_frame_interval
// 换算：值行与 data_migrations 标记同事务提交，崩溃既不会二次换算也不会漏记；
// 旧外部 ledger 命中时只回填标记。绕过 Set 直写 repo，因为 validateKnown 会
// 拒掉越界的旧小数值。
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
