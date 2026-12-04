package bootstrap

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/XingfenD/tag_file/internal/constant"
	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/pkg/storage"
	"gorm.io/gorm"
)

// DefaultDBPath is where a workspace keeps its database when the caller does
// not name one.
const DefaultDBPath = ".tagfile/tagfile.db"

// backupDBIfNeeded copies an existing database when its recorded version differs
// from the running one. needsWrite reports whether core_version still has to be
// written after a successful open and migrate; a missing database file is a
// first run, not a backup failure.
func backupDBIfNeeded(dbPath string) (needsWrite bool, err error) {
	versionFile := filepath.Join(filepath.Dir(dbPath), "core_version")

	prevVersion, err := os.ReadFile(versionFile)
	if err != nil {
		if !os.IsNotExist(err) {
			return false, fmt.Errorf("read version file: %w", err)
		}
		log.Printf("[bootstrap] First run, recording core version %s", constant.CoreVersion)
		return true, nil
	}

	prev := strings.TrimSpace(string(prevVersion))
	if prev == constant.CoreVersion {
		return false, nil
	}

	if prev != "" {
		info, statErr := os.Stat(dbPath)
		switch {
		case statErr == nil && info.Mode().IsRegular():
			backup := backupPath(dbPath, prev)
			if err := copyFile(dbPath, backup); err != nil {
				return false, err
			}
			// WAL mode keeps recent commits in the sidecar until a checkpoint;
			// a backup without it can silently lose them.
			for _, suffix := range []string{"-wal", "-shm"} {
				if err := copyIfExists(dbPath+suffix, backup+suffix); err != nil {
					return false, err
				}
			}
			log.Printf("[bootstrap] DB backed up: %s", backup)
		case statErr != nil && !os.IsNotExist(statErr):
			return false, fmt.Errorf("stat db for backup: %w", statErr)
		}
	} else {
		log.Printf("[bootstrap] First run, recording core version %s", constant.CoreVersion)
	}

	return true, nil
}

func backupPath(dbPath, prev string) string {
	ts := time.Now().Format("20060102_150405")
	return fmt.Sprintf("%s.bak.%s-%s.%s", dbPath, prev, constant.CoreVersion, ts)
}

func copyFile(srcPath, dstPath string) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return fmt.Errorf("open db for backup: %w", err)
	}
	defer src.Close()
	dst, err := os.Create(dstPath)
	if err != nil {
		return fmt.Errorf("create backup: %w", err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		return fmt.Errorf("copy db to backup: %w", err)
	}
	// Close is where buffered writes and the flush to disk report failure; a
	// backup that did not close cleanly must not be reported as good.
	if err := dst.Close(); err != nil {
		return fmt.Errorf("close backup: %w", err)
	}
	return nil
}

// copyIfExists copies a sidecar file when it is there; a missing -wal/-shm is
// the normal, fully checkpointed case rather than a backup failure.
func copyIfExists(srcPath, dstPath string) error {
	if _, err := os.Stat(srcPath); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("stat %s for backup: %w", srcPath, err)
	}
	return copyFile(srcPath, dstPath)
}

func writeVersionFile(dbPath string) error {
	workspaceDir := filepath.Dir(dbPath)
	if err := os.MkdirAll(workspaceDir, 0755); err != nil {
		return fmt.Errorf("ensure workspace dir: %w", err)
	}
	return os.WriteFile(filepath.Join(workspaceDir, "core_version"), []byte(constant.CoreVersion), 0644)
}

// LedgerPath is the legacy data-migration ledger written by earlier versions.
// It is read once to backfill data_migrations and never written again.
func LedgerPath() string {
	return LedgerPathAt(DefaultDBPath)
}

// LedgerPathAt is the legacy ledger beside the database at dbPath.
func LedgerPathAt(dbPath string) string {
	return filepath.Join(filepath.Dir(dbPath), "config_migrations")
}

func InitDB() (*gorm.DB, error) {
	return InitDBAt(DefaultDBPath)
}

// InitDBAt opens (creating if needed) the database at dbPath, migrates it, and
// only then records the running version. An absolute path lets a caller serve a
// workspace without changing the process working directory.
func InitDBAt(dbPath string) (*gorm.DB, error) {
	needsWrite, err := backupDBIfNeeded(dbPath)
	if err != nil {
		return nil, err
	}
	db, err := storage.Open(dbPath)
	if err != nil {
		return nil, err
	}
	if err := model.Migrate(db); err != nil {
		closeDB(db)
		return nil, err
	}
	if needsWrite {
		if err := writeVersionFile(dbPath); err != nil {
			closeDB(db)
			return nil, err
		}
	}
	return db, nil
}

func closeDB(db *gorm.DB) {
	if sqlDB, err := db.DB(); err == nil {
		_ = sqlDB.Close()
	}
}
