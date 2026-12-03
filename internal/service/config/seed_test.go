package config_test

import (
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	_ "github.com/XingfenD/tag_file/internal/service/ai"
	"github.com/XingfenD/tag_file/pkg/configschema"
	"gorm.io/gorm"
)

func configRows(t *testing.T, db *gorm.DB) map[string]model.Config {
	t.Helper()
	var rows []model.Config
	if err := db.Find(&rows).Error; err != nil {
		t.Fatalf("load config rows: %v", err)
	}
	got := make(map[string]model.Config, len(rows))
	for _, row := range rows {
		if _, dup := got[row.ConfigName]; dup {
			t.Errorf("config %s was seeded more than once", row.ConfigName)
		}
		got[row.ConfigName] = row
	}
	return got
}

// TestSeedCoversRegistry pins the link between the block registry and seeding:
// every registered box lands in a fresh database with its declared default and
// description, and running SeedDefaults twice stays idempotent.
func TestSeedCoversRegistry(t *testing.T) {
	svc, db := newTestService(t)

	for i := 0; i < 2; i++ {
		if err := svc.SeedDefaults(); err != nil {
			t.Fatalf("SeedDefaults run %d: %v", i+1, err)
		}
	}

	boxes := configschema.All()
	if len(boxes) == 0 {
		t.Fatal("schema block registry is empty")
	}
	rows := configRows(t, db)
	if len(rows) != len(boxes) {
		t.Fatalf("seeded %d rows, want %d registered keys", len(rows), len(boxes))
	}
	for _, b := range boxes {
		row, ok := rows[b.Key]
		if !ok {
			t.Errorf("registered config %s is missing from a fresh database", b.Key)
			continue
		}
		if row.ConfigValue != b.Default {
			t.Errorf("config %s = %q, want registered default %q", b.Key, row.ConfigValue, b.Default)
		}
		if row.Description != b.Description {
			t.Errorf("config %s description = %q, want %q", b.Key, row.Description, b.Description)
		}
	}
}

// A missing row is re-seeded from the registry default, while an existing row
// keeps the user's customized value.
func TestSeedFillsMissingKeyOnExistingDB(t *testing.T) {
	svc, db := newTestService(t)

	if err := svc.SeedDefaults(); err != nil {
		t.Fatalf("SeedDefaults: %v", err)
	}
	const missingKey = "ollama_model"
	if err := db.Where("config_name = ?", missingKey).Delete(&model.Config{}).Error; err != nil {
		t.Fatalf("drop %s: %v", missingKey, err)
	}

	if err := svc.SeedDefaults(); err != nil {
		t.Fatalf("SeedDefaults after dropping %s: %v", missingKey, err)
	}

	field, ok := configschema.Lookup(missingKey)
	if !ok {
		t.Fatalf("config %s is not registered in the schema", missingKey)
	}
	row, ok := configRows(t, db)[missingKey]
	if !ok {
		t.Fatalf("config %s was not re-seeded on the next run", missingKey)
	}
	if row.ConfigValue != field.Default {
		t.Errorf("re-seeded config %s = %q, want default %q", missingKey, row.ConfigValue, field.Default)
	}

	const customKey = "scan_exclude"
	const customVal = `["^custom$"]`
	if err := db.Model(&model.Config{}).Where("config_name = ?", customKey).
		Update("config_value", customVal).Error; err != nil {
		t.Fatalf("customize %s: %v", customKey, err)
	}
	if err := svc.SeedDefaults(); err != nil {
		t.Fatalf("SeedDefaults after customizing %s: %v", customKey, err)
	}

	row, ok = configRows(t, db)[customKey]
	if !ok {
		t.Fatalf("config %s disappeared", customKey)
	}
	if row.ConfigValue != customVal {
		t.Errorf("config %s = %q, want customized value %q", customKey, row.ConfigValue, customVal)
	}
}

// Any block registered into configschema is picked up by SeedDefaults without
// touching the config service.
func TestSeedCoversNewlyRegisteredField(t *testing.T) {
	svc, db := newTestService(t)

	configschema.RegisterBlockForTest(t, configschema.ConfigBlockDescriptor{
		ID:    "testseed_blk",
		Title: "种子覆盖测试块",
		Order: 999,
		InputBoxDescriptorList: []*configschema.InputBoxDescriptor{{
			Key:         "testseed_new",
			Label:       "测试",
			Description: "测试键",
			ValueType:   configschema.ValueString,
			Container:   configschema.ContainerSingle,
			Default:     "v",
		}},
	})

	if err := svc.SeedDefaults(); err != nil {
		t.Fatalf("SeedDefaults: %v", err)
	}

	row, ok := configRows(t, db)["testseed_new"]
	if !ok {
		t.Fatal("config testseed_new is missing: the seed step ignored the block registry")
	}
	if row.ConfigValue != "v" {
		t.Errorf("config testseed_new = %q, want %q", row.ConfigValue, "v")
	}
}
