package bootstrap

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/internal/constant"
	"github.com/XingfenD/tag_file/internal/model"
	"gorm.io/gorm"
)

func closeTestDB(t *testing.T, db *gorm.DB) {
	t.Helper()
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("raw handle: %v", err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatalf("close db: %v", err)
	}
}

func requireUsableDB(t *testing.T, db *gorm.DB) {
	t.Helper()
	if db == nil {
		t.Fatal("db = nil, want an open handle")
	}
	var f model.File
	if err := db.First(&f).Error; !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("files table is not readable: %v", err)
	}
}

// 版本变更的备份文件名要能一眼看出从哪个版本升到哪个版本，否则翻目录时
// 只能靠日志猜。版本文件尾随换行不能让文件名带上空白或重复触发备份。
func TestInitDBAtBacksUpIncomingVersion(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "tagfile.db")

	first, err := InitDBAt(dbPath)
	if err != nil {
		t.Fatalf("first InitDBAt: %v", err)
	}
	closeTestDB(t, first)

	if err := os.WriteFile(filepath.Join(dir, "core_version"), []byte("0.0.1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	db, err := InitDBAt(dbPath)
	if err != nil {
		t.Fatalf("second InitDBAt: %v", err)
	}
	requireUsableDB(t, db)
	closeTestDB(t, db)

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
	if !strings.HasPrefix(string(body), "SQLite format 3") {
		t.Errorf("backup content does not look like a SQLite database")
	}

	version, err := os.ReadFile(filepath.Join(dir, "core_version"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(version)) != constant.CoreVersion {
		t.Errorf("core_version = %q, want %s", version, constant.CoreVersion)
	}
}

func TestInitDBAtFirstRunRecordsVersion(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "tagfile.db")

	db, err := InitDBAt(dbPath)
	if err != nil {
		t.Fatalf("InitDBAt: %v", err)
	}
	requireUsableDB(t, db)
	closeTestDB(t, db)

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

func TestInitDBAtUnchangedVersionSkipsBackup(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "tagfile.db")

	first, err := InitDBAt(dbPath)
	if err != nil {
		t.Fatalf("initial InitDBAt: %v", err)
	}
	closeTestDB(t, first)

	for i := 0; i < 2; i++ {
		db, err := InitDBAt(dbPath)
		if err != nil {
			t.Fatalf("InitDBAt run %d: %v", i, err)
		}
		requireUsableDB(t, db)
		closeTestDB(t, db)
	}

	matches, _ := filepath.Glob(filepath.Join(dir, "*.bak.*"))
	if len(matches) != 0 {
		t.Errorf("unchanged version produced backups: %v", matches)
	}
}

// 打开或迁移失败时版本文件必须保持原值，下次启动仍会按版本差异做备份。
func TestInitDBAt_DoesNotBumpVersionWhenOpenOrMigrateFails(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "dbdir")
	if err := os.Mkdir(dbPath, 0o755); err != nil {
		t.Fatal(err)
	}
	versionFile := filepath.Join(dir, "core_version")
	if err := os.WriteFile(versionFile, []byte("0.16.0"), 0o644); err != nil {
		t.Fatal(err)
	}

	db, err := InitDBAt(dbPath)
	if err == nil {
		t.Fatal("InitDBAt on a directory path = nil error, want failure")
	}
	if db != nil {
		t.Errorf("db = %v, want nil on failure", db)
	}
	version, readErr := os.ReadFile(versionFile)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if strings.TrimSpace(string(version)) != "0.16.0" {
		t.Errorf("core_version = %q, want 0.16.0 after failure", version)
	}
}

// 版本文件存在但数据库尚未创建是首次建库，不是备份失败。
func TestInitDBAt_MissingDBFileWithOldVersionDoesNotFailBackup(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "tagfile.db")
	if err := os.WriteFile(filepath.Join(dir, "core_version"), []byte("0.16.0"), 0o644); err != nil {
		t.Fatal(err)
	}

	db, err := InitDBAt(dbPath)
	if err != nil {
		t.Fatalf("InitDBAt without db file: %v", err)
	}
	requireUsableDB(t, db)
	closeTestDB(t, db)

	matches, _ := filepath.Glob(filepath.Join(dir, "*.bak.*"))
	if len(matches) != 0 {
		t.Errorf("missing db produced backups: %v", matches)
	}
	version, err := os.ReadFile(filepath.Join(dir, "core_version"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(version)) != constant.CoreVersion {
		t.Errorf("core_version = %q, want %s", version, constant.CoreVersion)
	}
}

// WAL 模式下最近的提交可能还在 -wal 里；备份必须带上 sidecar，否则恢复出来的
// 库会缺数据。
func TestBackupDBIfNeeded_CarriesWALSidecar(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "tagfile.db")

	db, err := InitDBAt(dbPath)
	if err != nil {
		t.Fatalf("InitDBAt: %v", err)
	}
	closeTestDB(t, db)

	// backupDBIfNeeded only copies files, so a stand-in for the sidecar is
	// enough: what is asserted is that it lands next to the backup.
	walPath := dbPath + "-wal"
	if err := os.WriteFile(walPath, []byte("wal-frames"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "core_version"), []byte("0.0.1"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := backupDBIfNeeded(dbPath); err != nil {
		t.Fatalf("backupDBIfNeeded: %v", err)
	}

	matches, _ := filepath.Glob(filepath.Join(dir, "tagfile.db.bak.0.0.1-"+constant.CoreVersion+".*"))
	var backup string
	for _, m := range matches {
		if !strings.HasSuffix(m, "-wal") && !strings.HasSuffix(m, "-shm") {
			backup = m
		}
	}
	if backup == "" {
		t.Fatalf("backup files = %v, want one database backup", matches)
	}
	got, err := os.ReadFile(backup + "-wal")
	if err != nil {
		t.Fatalf("backup has no -wal sidecar: %v", err)
	}
	if string(got) != "wal-frames" {
		t.Errorf("-wal content = %q, want %q", got, "wal-frames")
	}
}
