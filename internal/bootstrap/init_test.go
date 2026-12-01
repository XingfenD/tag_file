package bootstrap

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/internal/constant"
)

// 版本变更的备份文件名要能一眼看出从哪个版本升到哪个版本，否则翻目录时
// 只能靠日志猜。版本文件尾随换行不能让文件名带上空白或重复触发备份。
func TestBackupFileNameCarriesBothVersions(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "tagfile.db")
	if err := os.WriteFile(dbPath, []byte("db-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "core_version"), []byte("0.0.1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := backupDBIfNeeded(dbPath); err != nil {
		t.Fatalf("backup: %v", err)
	}

	matches, err := filepath.Glob(filepath.Join(dir, "tagfile.db.bak.0.0.1-"+constant.CoreVersion+".*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		all, _ := filepath.Glob(filepath.Join(dir, "*.bak.*"))
		t.Fatalf("backup files = %v, want one named tagfile.db.bak.0.0.1-%s.*", all, constant.CoreVersion)
	}

	body, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "db-bytes" {
		t.Errorf("backup content = %q, want db-bytes", body)
	}

	version, err := os.ReadFile(filepath.Join(dir, "core_version"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(version)) != constant.CoreVersion {
		t.Errorf("core_version = %q, want %s", version, constant.CoreVersion)
	}
}

func TestBackupSkippedOnFirstRun(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "tagfile.db")
	if err := os.WriteFile(dbPath, []byte("db-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := backupDBIfNeeded(dbPath); err != nil {
		t.Fatalf("backup: %v", err)
	}

	matches, _ := filepath.Glob(filepath.Join(dir, "*.bak.*"))
	if len(matches) != 0 {
		t.Errorf("first run produced backups: %v", matches)
	}
	version, err := os.ReadFile(filepath.Join(dir, "core_version"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(version)) != constant.CoreVersion {
		t.Errorf("core_version = %q, want %s", version, constant.CoreVersion)
	}
}

func TestBackupSkippedWhenVersionUnchanged(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "tagfile.db")
	if err := os.WriteFile(dbPath, []byte("db-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "core_version"), []byte(constant.CoreVersion), 0o644); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 2; i++ {
		if err := backupDBIfNeeded(dbPath); err != nil {
			t.Fatalf("backup run %d: %v", i, err)
		}
	}

	matches, _ := filepath.Glob(filepath.Join(dir, "*.bak.*"))
	if len(matches) != 0 {
		t.Errorf("unchanged version produced backups: %v", matches)
	}
}
