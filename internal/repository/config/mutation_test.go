package config_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/XingfenD/tag_file/internal/model"
	repoConfig "github.com/XingfenD/tag_file/internal/repository/config"
	"github.com/XingfenD/tag_file/internal/testdb"
	"gorm.io/gorm"
	gormLogger "gorm.io/gorm/logger"
)

func valueOf(t *testing.T, db *gorm.DB, key string) string {
	t.Helper()
	var cfg model.Config
	if err := db.Where("config_name = ?", key).First(&cfg).Error; err != nil {
		t.Fatalf("read %s: %v", key, err)
	}
	return cfg.ConfigValue
}

type insertCounter struct {
	gormLogger.Interface
	mu sync.Mutex
	n  int
}

func (c *insertCounter) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	sql, _ := fc()
	if strings.Contains(sql, "INSERT INTO `config`") {
		c.mu.Lock()
		c.n++
		c.mu.Unlock()
	}
}

func countInserts(t *testing.T, db *gorm.DB) *insertCounter {
	t.Helper()
	counter := &insertCounter{Interface: gormLogger.Default.LogMode(gormLogger.Silent)}
	previous := db.Logger
	db.Logger = counter
	t.Cleanup(func() { db.Logger = previous })
	return counter
}

func TestSetMany_UpsertsEveryRowInOneStatement(t *testing.T) {
	db := testdb.New(t)
	repo := repoConfig.NewRepository(db)
	for _, key := range []string{"a", "b"} {
		if err := db.Create(&model.Config{ConfigName: key, ConfigValue: "old"}).Error; err != nil {
			t.Fatal(err)
		}
	}

	inserts := countInserts(t, db)
	if err := repo.SetMany(map[string]string{"a": "1", "b": "2", "c": "3"}); err != nil {
		t.Fatalf("SetMany: %v", err)
	}
	if inserts.n != 1 {
		t.Errorf("INSERT 语句 %d 条, want 1", inserts.n)
	}

	var count int64
	if err := db.Model(&model.Config{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Errorf("rows = %d, want 3", count)
	}
	for key, want := range map[string]string{"a": "1", "b": "2", "c": "3"} {
		if got := valueOf(t, db, key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func TestSeedMissing_InsertsOnlyMissingInOneStatement(t *testing.T) {
	db := testdb.New(t)
	repo := repoConfig.NewRepository(db)
	if err := db.Create(&model.Config{ConfigName: "a", ConfigValue: "keep"}).Error; err != nil {
		t.Fatal(err)
	}

	inserts := countInserts(t, db)
	err := repo.SeedMissing([]model.Config{
		{ConfigName: "a", ConfigValue: "default"},
		{ConfigName: "b", ConfigValue: "2"},
		{ConfigName: "c", ConfigValue: "3"},
	})
	if err != nil {
		t.Fatalf("SeedMissing: %v", err)
	}
	if inserts.n != 1 {
		t.Errorf("INSERT 语句 %d 条, want 1", inserts.n)
	}

	if got := valueOf(t, db, "a"); got != "keep" {
		t.Errorf("a = %q, want the existing value", got)
	}
	for key, want := range map[string]string{"b": "2", "c": "3"} {
		if got := valueOf(t, db, key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}
