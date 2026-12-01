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
)

// DefaultDBPath is where a workspace keeps its database when the caller does
// not name one.
const DefaultDBPath = ".tagfile/tagfile.db"

func backupDBIfNeeded(dbPath string) error {
	versionFile := filepath.Join(filepath.Dir(dbPath), "core_version")
	workspaceDir := filepath.Dir(dbPath)

	prevVersion, err := os.ReadFile(versionFile)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read version file: %w", err)
	}

	prev := strings.TrimSpace(string(prevVersion))
	if prev == constant.CoreVersion {
		return nil
	}

	if prev != "" {
		ts := time.Now().Format("20060102_150405")
		backupPath := fmt.Sprintf("%s.bak.%s-%s.%s", dbPath, prev, constant.CoreVersion, ts)
		src, err := os.Open(dbPath)
		if err != nil {
			return fmt.Errorf("open db for backup: %w", err)
		}
		defer src.Close()
		dst, err := os.Create(backupPath)
		if err != nil {
			return fmt.Errorf("create backup: %w", err)
		}
		defer dst.Close()
		if _, err := io.Copy(dst, src); err != nil {
			return fmt.Errorf("copy db to backup: %w", err)
		}
		log.Printf("[bootstrap] DB backed up: %s (version %s → %s)", backupPath, prev, constant.CoreVersion)
	} else {
		log.Printf("[bootstrap] First run, recording core version %s", constant.CoreVersion)
	}

	if err := os.MkdirAll(workspaceDir, 0755); err != nil {
		return fmt.Errorf("ensure workspace dir: %w", err)
	}
	return os.WriteFile(versionFile, []byte(constant.CoreVersion), 0644)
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

func InitDB() error {
	return InitDBAt(DefaultDBPath)
}

// InitDBAt opens (creating if needed) the database at dbPath and migrates it.
// An absolute path lets a caller serve a workspace without changing the process
// working directory.
func InitDBAt(dbPath string) error {
	if err := backupDBIfNeeded(dbPath); err != nil {
		return err
	}
	if err := storage.InitDB(dbPath); err != nil {
		return err
	}
	return model.Migrate(storage.GetDB())
}
