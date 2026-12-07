package config_test

import (
	"github.com/XingfenD/tag_file/internal/model"
	repoConfig "github.com/XingfenD/tag_file/internal/repository/config"
	"github.com/XingfenD/tag_file/internal/testdb"
	"gorm.io/gorm"
	"testing"
)

func valueOf(t *testing.T, db *gorm.DB, key string) string {
	t.Helper()
	var cfg model.Config
	if err := db.Where("config_name = ?", key).First(&cfg).Error; err != nil {
		t.Fatalf("read %s: %v", key, err)
	}
	return cfg.ConfigValue
}

func TestSetMany_UpsertsEveryRow(t *testing.T) {
	db := testdb.New(t)
	repo := repoConfig.NewRepository(db)
	for _, key := range []string{"a", "b"} {
		if err := db.Create(&model.Config{ConfigName: key, ConfigValue: "old"}).Error; err != nil {
			t.Fatal(err)
		}
	}

	if err := repo.SetMany(map[string]string{"a": "1", "b": "2", "c": "3"}); err != nil {
		t.Fatalf("SetMany: %v", err)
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

func TestSeedMissing_KeepsExistingAndInsertsMissing(t *testing.T) {
	db := testdb.New(t)
	repo := repoConfig.NewRepository(db)
	if err := db.Create(&model.Config{ConfigName: "a", ConfigValue: "keep"}).Error; err != nil {
		t.Fatal(err)
	}

	err := repo.SeedMissing([]model.Config{
		{ConfigName: "a", ConfigValue: "default"},
		{ConfigName: "b", ConfigValue: "2"},
		{ConfigName: "c", ConfigValue: "3"},
	})
	if err != nil {
		t.Fatalf("SeedMissing: %v", err)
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
