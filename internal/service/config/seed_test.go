package config_test

import (
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	_ "github.com/XingfenD/tag_file/internal/service/ai"
	"github.com/XingfenD/tag_file/pkg/configschema"
	"gorm.io/gorm"
)

// Key names and values are literals on purpose: this test pins what a fresh
// database actually holds, so changing a default on one side only (the seed
// table or the reader's fallback) fails here instead of drifting silently.
const (
	keyScanExclude                    = "scan_exclude"
	keyOllamaURL                      = "ollama_url"
	keyOllamaModel                    = "ollama_model"
	keyProvider                       = "ai_provider"
	keyOpenAIURL                      = "ai_openai_url"
	keyOpenAIModel                    = "ai_openai_model"
	keyOpenAIAPIKey                   = "ai_openai_api_key"
	keyAnthropicURL                   = "ai_anthropic_url"
	keyAnthropicModel                 = "ai_anthropic_model"
	keyAnthropicAPIKey                = "ai_anthropic_api_key"
	keyRefineProvider                 = "ai_refine_provider"
	keyRefineOllamaURL                = "ai_refine_ollama_url"
	keyRefineOllamaModel              = "ai_refine_ollama_model"
	keyRefineOpenAIURL                = "ai_refine_openai_url"
	keyRefineOpenAIModel              = "ai_refine_openai_model"
	keyRefineOpenAIAPIKey             = "ai_refine_openai_api_key"
	keyRefineAnthropicURL             = "ai_refine_anthropic_url"
	keyRefineAnthropicModel           = "ai_refine_anthropic_model"
	keyRefineAnthropicAPIKey          = "ai_refine_anthropic_api_key"
	keyFrameInterval                  = "ai_frame_interval"
	keyDiffThreshold                  = "ai_frame_diff_threshold"
	keyMaxFrames                      = "ai_max_frames"
	defaultScanExcludeValue           = `["^\\$RECYCLE\\.BIN$","^System Volume Information$","^\\."]`
	defaultOllamaURLValue             = "http://127.0.0.1:11434"
	defaultOllamaModelValue           = ""
	defaultProviderValue              = "ollama"
	defaultOpenAIURLValue             = "https://api.openai.com/v1"
	defaultOpenAIModelValue           = ""
	defaultOpenAIAPIKeyValue          = ""
	defaultAnthropicURLValue          = "https://api.anthropic.com"
	defaultAnthropicModelValue        = ""
	defaultAnthropicAPIKeyValue       = ""
	defaultRefineProviderValue        = "off"
	defaultRefineOllamaURLValue       = "http://127.0.0.1:11434"
	defaultRefineOllamaModelValue     = ""
	defaultRefineOpenAIURLValue       = "https://api.openai.com/v1"
	defaultRefineOpenAIModelValue     = ""
	defaultRefineOpenAIAPIKeyValue    = ""
	defaultRefineAnthropicURLValue    = "https://api.anthropic.com"
	defaultRefineAnthropicModelValue  = ""
	defaultRefineAnthropicAPIKeyValue = ""
	defaultFrameIntervalValue         = "10"
	defaultDiffThresholdValue         = "10"
	defaultMaxFramesValue             = "10"
	customizedScanExcludeValue        = `["^custom$"]`
)

// configRows returns every seeded config row keyed by name.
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

func requireRows(t *testing.T, rows map[string]model.Config, want map[string]string) {
	t.Helper()
	for name, wantValue := range want {
		row, ok := rows[name]
		if !ok {
			t.Errorf("config %s is missing from a fresh database", name)
			continue
		}
		if row.ConfigValue != wantValue {
			t.Errorf("config %s = %q, want %q", name, row.ConfigValue, wantValue)
		}
	}
}

func TestSeedDefaultConfig_FreshDatabaseGetsEveryKey(t *testing.T) {
	svc, db := newTestService(t)

	if err := svc.SeedDefaults(); err != nil {
		t.Fatalf("SeedDefaults: %v", err)
	}

	rows := configRows(t, db)
	if len(rows) != 22 {
		t.Fatalf("seeded %d config rows, want 22: %v", len(rows), rows)
	}
	requireRows(t, rows, map[string]string{
		keyScanExclude:           defaultScanExcludeValue,
		keyProvider:              defaultProviderValue,
		keyOllamaURL:             defaultOllamaURLValue,
		keyOllamaModel:           defaultOllamaModelValue,
		keyOpenAIURL:             defaultOpenAIURLValue,
		keyOpenAIModel:           defaultOpenAIModelValue,
		keyOpenAIAPIKey:          defaultOpenAIAPIKeyValue,
		keyAnthropicURL:          defaultAnthropicURLValue,
		keyAnthropicModel:        defaultAnthropicModelValue,
		keyAnthropicAPIKey:       defaultAnthropicAPIKeyValue,
		keyRefineProvider:        defaultRefineProviderValue,
		keyRefineOllamaURL:       defaultRefineOllamaURLValue,
		keyRefineOllamaModel:     defaultRefineOllamaModelValue,
		keyRefineOpenAIURL:       defaultRefineOpenAIURLValue,
		keyRefineOpenAIModel:     defaultRefineOpenAIModelValue,
		keyRefineOpenAIAPIKey:    defaultRefineOpenAIAPIKeyValue,
		keyRefineAnthropicURL:    defaultRefineAnthropicURLValue,
		keyRefineAnthropicModel:  defaultRefineAnthropicModelValue,
		keyRefineAnthropicAPIKey: defaultRefineAnthropicAPIKeyValue,
		keyFrameInterval:         defaultFrameIntervalValue,
		keyDiffThreshold:         defaultDiffThresholdValue,
		keyMaxFrames:             defaultMaxFramesValue,
	})
}

// An existing database that already has scan_exclude (and no AI keys) must get
// the new keys without losing the user's value: an early return on the first
// key would skip every later one forever.
func TestSeedDefaultConfig_AddsNewKeysAndKeepsCustomizedValue(t *testing.T) {
	svc, db := newTestService(t)
	if err := svc.SeedDefaults(); err != nil {
		t.Fatalf("SeedDefaults: %v", err)
	}
	if err := db.Model(&model.Config{}).Where("config_name = ?", keyScanExclude).
		Update("config_value", customizedScanExcludeValue).Error; err != nil {
		t.Fatalf("customize scan_exclude: %v", err)
	}
	if err := db.Where("config_name <> ?", keyScanExclude).Delete(&model.Config{}).Error; err != nil {
		t.Fatalf("drop AI keys: %v", err)
	}

	if err := svc.SeedDefaults(); err != nil {
		t.Fatalf("SeedDefaults after upgrade: %v", err)
	}

	rows := configRows(t, db)
	if len(rows) != 22 {
		t.Fatalf("seeded %d config rows, want 22: %v", len(rows), rows)
	}
	requireRows(t, rows, map[string]string{
		keyScanExclude:           customizedScanExcludeValue,
		keyProvider:              defaultProviderValue,
		keyOllamaURL:             defaultOllamaURLValue,
		keyOllamaModel:           defaultOllamaModelValue,
		keyOpenAIURL:             defaultOpenAIURLValue,
		keyOpenAIModel:           defaultOpenAIModelValue,
		keyOpenAIAPIKey:          defaultOpenAIAPIKeyValue,
		keyAnthropicURL:          defaultAnthropicURLValue,
		keyAnthropicModel:        defaultAnthropicModelValue,
		keyAnthropicAPIKey:       defaultAnthropicAPIKeyValue,
		keyRefineProvider:        defaultRefineProviderValue,
		keyRefineOllamaURL:       defaultRefineOllamaURLValue,
		keyRefineOllamaModel:     defaultRefineOllamaModelValue,
		keyRefineOpenAIURL:       defaultRefineOpenAIURLValue,
		keyRefineOpenAIModel:     defaultRefineOpenAIModelValue,
		keyRefineOpenAIAPIKey:    defaultRefineOpenAIAPIKeyValue,
		keyRefineAnthropicURL:    defaultRefineAnthropicURLValue,
		keyRefineAnthropicModel:  defaultRefineAnthropicModelValue,
		keyRefineAnthropicAPIKey: defaultRefineAnthropicAPIKeyValue,
		keyFrameInterval:         defaultFrameIntervalValue,
		keyDiffThreshold:         defaultDiffThresholdValue,
		keyMaxFrames:             defaultMaxFramesValue,
	})
}

func TestSeedDefaultConfig_RerunSeedsNothingNew(t *testing.T) {
	svc, db := newTestService(t)

	for i := 0; i < 2; i++ {
		if err := svc.SeedDefaults(); err != nil {
			t.Fatalf("SeedDefaults run %d: %v", i+1, err)
		}
	}

	rows := configRows(t, db)
	if len(rows) != 22 {
		t.Fatalf("after two runs %d config rows, want 22: %v", len(rows), rows)
	}
	var count int64
	for _, name := range []string{
		keyScanExclude, keyProvider,
		keyOllamaURL, keyOllamaModel,
		keyOpenAIURL, keyOpenAIModel, keyOpenAIAPIKey,
		keyAnthropicURL, keyAnthropicModel, keyAnthropicAPIKey,
		keyRefineProvider,
		keyRefineOllamaURL, keyRefineOllamaModel,
		keyRefineOpenAIURL, keyRefineOpenAIModel, keyRefineOpenAIAPIKey,
		keyRefineAnthropicURL, keyRefineAnthropicModel, keyRefineAnthropicAPIKey,
		keyFrameInterval, keyDiffThreshold, keyMaxFrames,
	} {
		if err := db.Model(&model.Config{}).
			Where("config_name = ?", name).Count(&count).Error; err != nil {
			t.Fatalf("count %s: %v", name, err)
		}
		if count != 1 {
			t.Errorf("config %s has %d rows, want exactly 1", name, count)
		}
	}
}

// TestSeedCoversRegistry pins the link between the block registry and the seed
// step: every registered input box must land in a fresh database with the value
// and description declared by its descriptor.
func TestSeedCoversRegistry(t *testing.T) {
	svc, db := newTestService(t)

	if err := svc.SeedDefaults(); err != nil {
		t.Fatalf("SeedDefaults: %v", err)
	}

	boxes := configschema.All()
	if len(boxes) == 0 {
		t.Fatal("schema block registry is empty")
	}
	rows := configRows(t, db)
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

// A missing row is re-seeded from the registry default, but an existing row is
// never overwritten: a user's customized value survives a restart.
func TestSeedFillsMissingKeyOnExistingDB(t *testing.T) {
	svc, db := newTestService(t)

	if err := svc.SeedDefaults(); err != nil {
		t.Fatalf("SeedDefaults: %v", err)
	}
	if err := db.Where("config_name = ?", keyOllamaModel).Delete(&model.Config{}).Error; err != nil {
		t.Fatalf("drop %s: %v", keyOllamaModel, err)
	}

	if err := svc.SeedDefaults(); err != nil {
		t.Fatalf("SeedDefaults after dropping %s: %v", keyOllamaModel, err)
	}

	field, ok := configschema.Lookup(keyOllamaModel)
	if !ok {
		t.Fatalf("config %s is not registered in the schema", keyOllamaModel)
	}
	row, ok := configRows(t, db)[keyOllamaModel]
	if !ok {
		t.Fatalf("config %s was not re-seeded on the next run", keyOllamaModel)
	}
	if row.ConfigValue != field.Default {
		t.Errorf("re-seeded config %s = %q, want default %q", keyOllamaModel, row.ConfigValue, field.Default)
	}

	if err := db.Model(&model.Config{}).Where("config_name = ?", keyScanExclude).
		Update("config_value", customizedScanExcludeValue).Error; err != nil {
		t.Fatalf("customize scan_exclude: %v", err)
	}
	if err := svc.SeedDefaults(); err != nil {
		t.Fatalf("SeedDefaults after customizing scan_exclude: %v", err)
	}

	row, ok = configRows(t, db)[keyScanExclude]
	if !ok {
		t.Fatalf("config %s disappeared", keyScanExclude)
	}
	if row.ConfigValue != customizedScanExcludeValue {
		t.Errorf("config %s = %q, want the customized value %q to be preserved",
			keyScanExclude, row.ConfigValue, customizedScanExcludeValue)
	}
}

// TestSeedCoversNewlyRegisteredField is the behaviour the seed step owes the
// registry: a key registered by a package the seed step never knew about must
// still reach a fresh database.
//
// It MUST stay the last test in this file. configschema.RegisterBlock mutates a
// process-global registry, so every SeedDefaults running after it would seed
// one extra row and break the literal 22-row assertions above. The block uses
// its own ID ("testseed_blk") because "scan" is already registered by
// bootstrap's own config_schema.go init.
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
