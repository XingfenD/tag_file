package ai_test

import (
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/ai"
	"github.com/XingfenD/tag_file/pkg/configschema"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var aiSchema = configschema.NewRegistry(ai.ConfigBlock())

// ai 配置 Schema 的注册不变量（从 ConfigBlock 自身推导，不逐字段抄写）：
// 注册表保留声明的全部键、每个键的默认值通过自身校验、secret 语义与
// *_api_key 命名一致、ShowIf 指向已注册的键。
func TestConfigBlockInvariants(t *testing.T) {
	declared := ai.ConfigBlock()
	b := aiSchema.BlockOf(declared.ID)
	if b == nil {
		t.Fatalf("注册表未保留块 %q", declared.ID)
	}
	if len(b.InputBoxDescriptorList) != len(declared.InputBoxDescriptorList) {
		t.Fatalf("块内描述符数 = %d, 声明 %d", len(b.InputBoxDescriptorList), len(declared.InputBoxDescriptorList))
	}
	for _, d := range b.InputBoxDescriptorList {
		t.Run(d.Key, func(t *testing.T) {
			if d.Label == "" {
				t.Error("Label 为空")
			}
			if err := configschema.Validate(*d, d.Default); err != nil {
				t.Errorf("默认值 %q 未通过自身校验: %v", d.Default, err)
			}
			if secret := strings.HasSuffix(d.Key, "_api_key"); d.IsSecret() != secret {
				t.Errorf("IsSecret() = %v, 与命名后缀 %q 不一致", d.IsSecret(), d.Key)
			}
			if d.ShowIf != nil {
				if _, ok := aiSchema.Lookup(d.ShowIf.Key); !ok {
					t.Errorf("ShowIf 指向未注册的键 %q", d.ShowIf.Key)
				}
			}
		})
	}
}

// 两个 provider 枚举必须经 oneof 拒绝集合外取值，整理组默认 off（新库
// 安全态）；这是设置页写入路径依赖的两条契约，其余 schema 细节由
// configschema 包的原语测试负责。
func TestConfigBlockProviderEnums(t *testing.T) {
	setupTestDB(t)

	cfg := newConfigSvc(t)
	for _, key := range []string{ai.KeyProvider, ai.KeyRefineProvider} {
		if err := cfg.Set(key, "bogus"); err == nil {
			t.Errorf("%s 接受了枚举外取值, oneof 未生效", key)
		}
	}
	d, ok := aiSchema.Lookup(ai.KeyRefineProvider)
	if !ok {
		t.Fatal("ai_refine_provider 未注册")
	}
	if d.Default != ai.RefineOff {
		t.Errorf("整理组 Default = %q, want %q", d.Default, ai.RefineOff)
	}
}

// seedRaw writes a value straight into the config table, bypassing the
// validating service. The read side must tolerate garbage that predates or
// escapes validation, so the fallback tests need a way to plant it.
func seedRaw(t *testing.T, key, value string) {
	t.Helper()
	if err := dbOf(t).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "config_name"}},
		DoUpdates: clause.AssignmentColumns([]string{"config_value"}),
	}).Create(&model.Config{ConfigName: key, ConfigValue: value}).Error; err != nil {
		t.Fatalf("seed %s: %v", key, err)
	}
}

func TestAISettings_DefaultsWhenUnset(t *testing.T) {
	setupTestDB(t)

	got := newAISvc(t).Settings()
	if got.Vision.Ollama.URL != "http://127.0.0.1:11434" {
		t.Fatalf("OllamaURL = %q, want default http://127.0.0.1:11434", got.Vision.Ollama.URL)
	}
	if got.Vision.Ollama.Model != "" {
		t.Fatalf("OllamaModel = %q, want empty (means not configured)", got.Vision.Ollama.Model)
	}
	if got.FrameInterval != 1 {
		t.Fatalf("FrameInterval = %v, want default 1", got.FrameInterval)
	}
	if got.DiffThreshold != 10 {
		t.Fatalf("DiffThreshold = %d, want default 10", got.DiffThreshold)
	}
	if got.MaxFrames != 10 {
		t.Fatalf("MaxFrames = %d, want default 10", got.MaxFrames)
	}
	if got.Vision.Provider != ai.ProviderOllama {
		t.Fatalf("Provider = %q, want default ollama", got.Vision.Provider)
	}
	if got.Vision.OpenAI.URL != "https://api.openai.com/v1" {
		t.Fatalf("OpenAIURL = %q, want default https://api.openai.com/v1", got.Vision.OpenAI.URL)
	}
	if got.Vision.Anthropic.URL != "https://api.anthropic.com" {
		t.Fatalf("AnthropicURL = %q, want default https://api.anthropic.com", got.Vision.Anthropic.URL)
	}
	if got.Vision.OpenAI.Model != "" || got.Vision.Anthropic.Model != "" || got.Vision.OpenAI.APIKey != "" || got.Vision.Anthropic.APIKey != "" {
		t.Fatalf("未配置的模型/密钥应为空串, got %+v", got)
	}
}

// 读侧对非法 ai_provider 的容忍与 intSetting 同形：回落 ollama，绝不 panic。
// "Ollama"/"OPENAI" 大小写不匹配也算非法——枚举值是封闭集合，不做归一化。
func TestAISettings_ProviderFallsBackOnUnknown(t *testing.T) {
	setupTestDB(t)

	for _, raw := range []string{"bogus", "", "Ollama", "OPENAI"} {
		seedRaw(t, ai.KeyProvider, raw)
		if got := newAISvc(t).Settings().Vision.Provider; got != ai.ProviderOllama {
			t.Fatalf("Provider for wire %q = %q, want fallback ollama", raw, got)
		}
	}

	// 合法值原样读出；经 Set 写入证明 oneof 注册表接线成立。
	cfg := newConfigSvc(t)
	for _, p := range []string{ai.ProviderOpenAI, ai.ProviderAnthropic, ai.ProviderOllama} {
		if err := cfg.Set(ai.KeyProvider, p); err != nil {
			t.Fatalf("set ai_provider=%s: %v", p, err)
		}
		if got := newAISvc(t).Settings().Vision.Provider; got != p {
			t.Fatalf("Provider = %q, want %q", got, p)
		}
	}
}

func TestAISettings_ReadsProviderCredentials(t *testing.T) {
	setupTestDB(t)

	cfg := newConfigSvc(t)
	set := func(key, value string) {
		t.Helper()
		if err := cfg.Set(key, value); err != nil {
			t.Fatalf("set %s: %v", key, err)
		}
	}
	set(ai.KeyProvider, ai.ProviderOpenAI)
	set(ai.KeyOpenAIURL, "http://127.0.0.1:8000/v1")
	set(ai.KeyOpenAIModel, "qwen2.5-vl")
	set(ai.KeyOpenAIAPIKey, "sk-local")

	got := newAISvc(t).Settings()
	if got.Vision.Provider != ai.ProviderOpenAI || got.Vision.OpenAI.URL != "http://127.0.0.1:8000/v1" ||
		got.Vision.OpenAI.Model != "qwen2.5-vl" || got.Vision.OpenAI.APIKey != "sk-local" {
		t.Fatalf("Settings 未读出 openai 凭据: %+v", got)
	}
}

func TestAISettings_ReadsConfigAndFallsBackOnGarbage(t *testing.T) {
	setupTestDB(t)

	cfgSvc := newConfigSvc(t)
	set := func(key, value string) {
		t.Helper()
		if err := cfgSvc.Set(key, value); err != nil {
			t.Fatalf("set %s: %v", key, err)
		}
	}
	set("ai_max_frames", "25")
	// 定点数 wire：整数 5 = 0.5 秒（Shift=1）。读侧只认整数，小数只存在于显示层。
	seedRaw(t, "ai_frame_interval", "5")
	seedRaw(t, "ai_frame_diff_threshold", "not-a-number")
	set("ollama_model", "qwen2.5vl:7b")

	got := newAISvc(t).Settings()

	if got.MaxFrames != 25 {
		t.Fatalf("MaxFrames = %d, want 25", got.MaxFrames)
	}
	if got.FrameInterval != 0.5 {
		t.Fatalf("FrameInterval = %v, want 0.5 (wire \"5\" / 10^1)", got.FrameInterval)
	}
	if got.DiffThreshold != 10 {
		t.Fatalf("DiffThreshold = %d, want fallback 10 on unparseable value", got.DiffThreshold)
	}
	if got.Vision.Ollama.Model != "qwen2.5vl:7b" {
		t.Fatalf("OllamaModel = %q, want qwen2.5vl:7b", got.Vision.Ollama.Model)
	}
}

// 旧格式小数 wire（如 "0.5"）在定点数读侧不是整数，必须当成解析
// 失败，回落默认值 1.0——绝不 panic、也绝不读出 0.5 或 5.0；"0" 非正数同样
// 回落（0 会让抽帧失去意义）。
func TestAISettings_LegacyDecimalWireFallsBackToDefault(t *testing.T) {
	setupTestDB(t)

	for _, raw := range []string{"0.5", "abc", "0"} {
		seedRaw(t, "ai_frame_interval", raw)
		if got := newAISvc(t).Settings().FrameInterval; got != 1 {
			t.Fatalf("FrameInterval for wire %q = %v, want fallback 1", raw, got)
		}
	}
}

func TestAISettings_RejectsNonPositiveNumbers(t *testing.T) {
	setupTestDB(t)

	seedRaw(t, "ai_max_frames", "0")
	seedRaw(t, "ai_frame_interval", "-1")
	seedRaw(t, "ai_frame_diff_threshold", "0")

	got := newAISvc(t).Settings()

	if got.MaxFrames != 10 {
		t.Fatalf("MaxFrames = %d, want fallback 10 on non-positive value", got.MaxFrames)
	}
	if got.FrameInterval != 1 {
		t.Fatalf("FrameInterval = %v, want fallback 1 on non-positive value", got.FrameInterval)
	}
	// 0 would keep every frame and defeat the dedupe filter, so it falls back too.
	if got.DiffThreshold != 10 {
		t.Fatalf("DiffThreshold = %d, want fallback 10 on zero threshold", got.DiffThreshold)
	}
}

// ai_max_frames is read into ffmpeg's -frames:v (multiplied by 10) and every
// extracted JPEG is held in process memory, so an unbounded value is a typo away
// from OOM-killing the WebUI. Values above maxFramesLimit fall back to the
// default exactly like any other unusable value.
func TestAISettings_RejectsMaxFramesAboveBound(t *testing.T) {
	setupTestDB(t)

	cfgSvc := newConfigSvc(t)
	set := func(key, value string) {
		t.Helper()
		if err := cfgSvc.Set(key, value); err != nil {
			t.Fatalf("set %s: %v", key, err)
		}
	}

	for _, raw := range []string{"201", "100000"} {
		seedRaw(t, "ai_max_frames", raw)
		if got := newAISvc(t).Settings(); got.MaxFrames != 10 {
			t.Fatalf("MaxFrames = %d for %q, want fallback 10 above the bound", got.MaxFrames, raw)
		}
	}

	// The bound is inclusive.
	set("ai_max_frames", "200")

	if got := newAISvc(t).Settings(); got.MaxFrames != 200 {
		t.Fatalf("MaxFrames = %d, want 200 (the bound is inclusive)", got.MaxFrames)
	}
}

// 整理端点组默认 off：新键即使一个都没配过，Settings 也必须读出 off 与
// 同识图组一致的 URL 默认值，识图组的默认值不受牵连。
func TestSettings_RefineDefaults(t *testing.T) {
	setupTestDB(t)

	got := newAISvc(t).Settings()

	if got.Vision.Provider != ai.ProviderOllama {
		t.Fatalf("Provider = %q, want default ollama (识图组不受新增枚举影响)", got.Vision.Provider)
	}
	if got.Refine.Provider != ai.RefineOff {
		t.Fatalf("RefineProvider = %q, want default off", got.Refine.Provider)
	}
	if got.Refine.Ollama.URL != "http://127.0.0.1:11434" {
		t.Fatalf("RefineOllamaURL = %q, want default http://127.0.0.1:11434", got.Refine.Ollama.URL)
	}
	if got.Refine.OpenAI.URL != "https://api.openai.com/v1" {
		t.Fatalf("RefineOpenAIURL = %q, want default https://api.openai.com/v1", got.Refine.OpenAI.URL)
	}
	if got.Refine.Anthropic.URL != "https://api.anthropic.com" {
		t.Fatalf("RefineAnthropicURL = %q, want default https://api.anthropic.com", got.Refine.Anthropic.URL)
	}
	if got.Refine.Ollama.Model != "" || got.Refine.OpenAI.Model != "" || got.Refine.Anthropic.Model != "" ||
		got.Refine.OpenAI.APIKey != "" || got.Refine.Anthropic.APIKey != "" {
		t.Fatalf("未配置的整理模型/密钥应为空串, got %+v", got)
	}
}

// 读侧对非法 ai_refine_provider 的容忍与 ai_provider 同形：回落 off（枚举
// 首项 = DefaultRefineProvider，即安全态）。"Off"/"OPENAI" 大小写漂移也算
// 非法——封闭集合不做归一化。
func TestSettings_RefineProviderFallback(t *testing.T) {
	setupTestDB(t)

	for _, raw := range []string{"bogus", "", "Off", "OPENAI"} {
		seedRaw(t, ai.KeyRefineProvider, raw)
		if got := newAISvc(t).Settings().Refine.Provider; got != ai.RefineOff {
			t.Fatalf("RefineProvider for wire %q = %q, want fallback off", raw, got)
		}
	}

	// 合法值原样读出；经 Set 写入证明 oneof 注册表接线成立。
	cfg := newConfigSvc(t)
	for _, p := range []string{ai.RefineOff, ai.ProviderOllama, ai.ProviderOpenAI, ai.ProviderAnthropic} {
		if err := cfg.Set(ai.KeyRefineProvider, p); err != nil {
			t.Fatalf("set ai_refine_provider=%s: %v", p, err)
		}
		if got := newAISvc(t).Settings().Refine.Provider; got != p {
			t.Fatalf("RefineProvider = %q, want %q", got, p)
		}
	}
}

// 整理键各读各的：两组 URL 默认值逐字相同，Settings() 若把整理字段接到
// 识图键上，默认值测试无法察觉——这里用不同的自定值把串线钉死。
func TestSettings_RefineCredentialsAreIndependent(t *testing.T) {
	setupTestDB(t)

	cfg := newConfigSvc(t)
	set := func(key, value string) {
		t.Helper()
		if err := cfg.Set(key, value); err != nil {
			t.Fatalf("set %s: %v", key, err)
		}
	}
	set(ai.KeyRefineProvider, ai.ProviderOpenAI)
	set(ai.KeyRefineOpenAIURL, "http://127.0.0.1:8001/v1")
	set(ai.KeyRefineOpenAIModel, "qwen3-max")
	set(ai.KeyRefineOpenAIAPIKey, "sk-refine")
	set(ai.KeyOpenAIURL, "http://127.0.0.1:8000/v1")
	set(ai.KeyOpenAIModel, "qwen2.5-vl")

	got := newAISvc(t).Settings()
	if got.Refine.OpenAI.URL != "http://127.0.0.1:8001/v1" || got.Refine.OpenAI.Model != "qwen3-max" ||
		got.Refine.OpenAI.APIKey != "sk-refine" {
		t.Fatalf("Settings 未读出整理端点凭据: %+v", got)
	}
	if got.Vision.OpenAI.URL != "http://127.0.0.1:8000/v1" || got.Vision.OpenAI.Model != "qwen2.5-vl" {
		t.Fatalf("识图凭据被整理组写串: %+v", got)
	}
}

// ai_frame_diff_threshold is bounded by the hash, not by memory: dHash is 64 bits
// (diff.go), so no Hamming distance above 64 exists and a larger threshold drops
// every frame but the first — a whole video silently tagged from one still. That
// is as unusable as a negative number, so it takes the same logged fallback.
func TestAISettings_RejectsDiffThresholdAboveBound(t *testing.T) {
	setupTestDB(t)

	cfgSvc := newConfigSvc(t)
	set := func(key, value string) {
		t.Helper()
		if err := cfgSvc.Set(key, value); err != nil {
			t.Fatalf("set %s: %v", key, err)
		}
	}

	for _, raw := range []string{"65", "1000"} {
		seedRaw(t, "ai_frame_diff_threshold", raw)
		if got := newAISvc(t).Settings(); got.DiffThreshold != 10 {
			t.Fatalf("DiffThreshold = %d for %q, want fallback 10 above the 64-bit bound", got.DiffThreshold, raw)
		}
	}

	// The bound is inclusive: 64 is the largest distance two hashes can differ by.
	set("ai_frame_diff_threshold", "64")

	if got := newAISvc(t).Settings(); got.DiffThreshold != 64 {
		t.Fatalf("DiffThreshold = %d, want 64 (the bound is inclusive)", got.DiffThreshold)
	}
}

func TestSettings_SingleBatchQuery(t *testing.T) {
	setupTestDB(t)

	queries := 0
	const cb = "test:count_settings_queries"
	dbOf(t).Callback().Query().Before("gorm:query").Register(cb, func(*gorm.DB) { queries++ })
	t.Cleanup(func() { dbOf(t).Callback().Query().Remove(cb) })

	got := newAISvc(t).Settings()
	if got.Vision.Provider != ai.ProviderOllama {
		t.Fatalf("Provider = %q, want the ollama default", got.Vision.Provider)
	}
	if queries > 2 {
		t.Fatalf("Settings issued %d queries, want at most 2 (one batch read)", queries)
	}
}
