package ai

import (
	"fmt"
	"log"
	"math"
	"strconv"
)

// Config keys of the vision tagging feature and of its optional second-stage
// refine endpoint (ai_refine_*).
const (
	KeyProvider = "ai_provider"

	KeyOllamaURL       = "ollama_url"
	KeyOllamaModel     = "ollama_model"
	KeyOpenAIURL       = "ai_openai_url"
	KeyOpenAIModel     = "ai_openai_model"
	KeyOpenAIAPIKey    = "ai_openai_api_key"
	KeyAnthropicURL    = "ai_anthropic_url"
	KeyAnthropicModel  = "ai_anthropic_model"
	KeyAnthropicAPIKey = "ai_anthropic_api_key"

	KeyRefineProvider = "ai_refine_provider"

	KeyRefineOllamaURL       = "ai_refine_ollama_url"
	KeyRefineOllamaModel     = "ai_refine_ollama_model"
	KeyRefineOpenAIURL       = "ai_refine_openai_url"
	KeyRefineOpenAIModel     = "ai_refine_openai_model"
	KeyRefineOpenAIAPIKey    = "ai_refine_openai_api_key"
	KeyRefineAnthropicURL    = "ai_refine_anthropic_url"
	KeyRefineAnthropicModel  = "ai_refine_anthropic_model"
	KeyRefineAnthropicAPIKey = "ai_refine_anthropic_api_key"

	KeyFrameInterval = "ai_frame_interval"
	KeyDiffThreshold = "ai_frame_diff_threshold"
	KeyMaxFrames     = "ai_max_frames"
)

// Providers of the ai_provider enum. The set is closed: anything else read from
// the config table takes the logged fallback to DefaultProvider.
const (
	ProviderOllama    = "ollama"
	ProviderOpenAI    = "openai"
	ProviderAnthropic = "anthropic"
)

// RefineOff is the extra member of the ai_refine_provider enum that disables
// stage two; the endpoint values themselves are the shared Provider* constants
// above, so both enums can never drift apart.
const RefineOff = "off"

// Default values as stored in the config table. config.Service.SeedDefaults
// seeds a fresh database from these and Settings falls back to them, so the
// two can never disagree; an empty model of the active provider means
// "not configured" and the recognition path reports it.
const (
	DefaultProvider = ProviderOllama

	// The refine group shares the vision group's URL and empty model/key
	// defaults below — the two groups can never disagree by construction. Its
	// enum lands on off, the state that keeps the pipeline single-stage.
	DefaultRefineProvider = RefineOff

	DefaultOllamaURL       = "http://127.0.0.1:11434"
	DefaultOllamaModel     = ""
	DefaultOpenAIURL       = "https://api.openai.com/v1"
	DefaultOpenAIModel     = ""
	DefaultOpenAIAPIKey    = ""
	DefaultAnthropicURL    = "https://api.anthropic.com"
	DefaultAnthropicModel  = ""
	DefaultAnthropicAPIKey = ""

	DefaultFrameInterval = "10" // 定点数 wire：整数 10 = 1.0 秒（Shift=1）
	DefaultDiffThreshold = "10"
	DefaultMaxFrames     = "10"
)

// FrameIntervalShift is the fixed-point decimal shift for ai_frame_interval.
// The stored wire is an integer n meaning n / 10^FrameIntervalShift seconds, so
// Shift=1 turns the legacy seconds value "1" into the wire "10" (still 1.0s).
// It lives here next to the key and default it scales: the declaration in
// config_schema.go and MigrateFrameIntervalStorage both reference it.
const FrameIntervalShift = 1

// Bounds of the numeric keys, both enforced through intSetting's logged
// fallback and exported so the WebUI's config schema validates writes against
// the exact same limits the runtime reads with.
//
// MaxFramesLimit caps ai_max_frames because Extract hands ffmpeg
// -frames:v maxFrames*10 and then reads every JPEG it writes back into process
// memory: an unbounded setting one typo away (1000 -> ~10,000 frames) would
// OOM-kill the WebUI. 200 sits far above the default of 10, so no legitimate
// workflow reaches it.
//
// MaxDiffThreshold caps ai_frame_diff_threshold at the width of the hash: dHash
// is 64 bits (diff.go), so a Hamming distance above 64 can never occur and a
// threshold greater than 64 keeps the first frame and drops every other one —
// an unusable value that would silently tag a whole video from one still, with
// nothing in the review queue to notice it.
const (
	MaxFramesLimit   = 200
	MaxDiffThreshold = 64
)

// Typed forms of the string defaults above, derived rather than restated.
var (
	defaultFrameInterval = float64(mustParseInt(DefaultFrameInterval)) / math.Pow(10, float64(FrameIntervalShift))
	defaultDiffThreshold = mustParseInt(DefaultDiffThreshold)
	defaultMaxFrames     = mustParseInt(DefaultMaxFrames)
)

func mustParseInt(raw string) int {
	value, err := strconv.Atoi(raw)
	if err != nil {
		panic(fmt.Sprintf("ai: default config value %q is not an integer", raw))
	}
	return value
}

// Settings is the user-facing configuration snapshot of one recognition run.
type Settings struct {
	Provider string

	OllamaURL   string
	OllamaModel string

	OpenAIURL    string
	OpenAIModel  string
	OpenAIAPIKey string

	AnthropicURL    string
	AnthropicModel  string
	AnthropicAPIKey string

	RefineProvider string

	RefineOllamaURL   string
	RefineOllamaModel string

	RefineOpenAIURL    string
	RefineOpenAIModel  string
	RefineOpenAIAPIKey string

	RefineAnthropicURL    string
	RefineAnthropicModel  string
	RefineAnthropicAPIKey string

	FrameInterval float64
	DiffThreshold int
	MaxFrames     int
}

// visionEndpoint gathers the active vision provider's flat fields into one
// EndpointConfig. This switch and refineEndpoint are the only per-stage
// field mappings; unknown provider values land on the Ollama fields,
// mirroring providerSetting's closed-enum fallback.
func (s Settings) visionEndpoint() EndpointConfig {
	e := EndpointConfig{Provider: s.Provider}
	switch s.Provider {
	case ProviderOpenAI:
		e.URL, e.Model, e.APIKey = s.OpenAIURL, s.OpenAIModel, s.OpenAIAPIKey
	case ProviderAnthropic:
		e.URL, e.Model, e.APIKey = s.AnthropicURL, s.AnthropicModel, s.AnthropicAPIKey
	default:
		e.Provider = ProviderOllama
		e.URL, e.Model = s.OllamaURL, s.OllamaModel
	}
	return e
}

// refineEndpoint gathers the configured refine provider's flat fields; the
// stage label makes its empty-model error name 整理端点. An off provider maps
// onto the Ollama fields like any unknown value — the off guard lives at
// refineEnabled/checkRefineModel, never here.
func (s Settings) refineEndpoint() EndpointConfig {
	e := EndpointConfig{Provider: s.RefineProvider, stage: "整理端点的"}
	switch s.RefineProvider {
	case ProviderOpenAI:
		e.URL, e.Model, e.APIKey = s.RefineOpenAIURL, s.RefineOpenAIModel, s.RefineOpenAIAPIKey
	case ProviderAnthropic:
		e.URL, e.Model, e.APIKey = s.RefineAnthropicURL, s.RefineAnthropicModel, s.RefineAnthropicAPIKey
	default:
		e.Provider = ProviderOllama
		e.URL, e.Model = s.RefineOllamaURL, s.RefineOllamaModel
	}
	return e
}

// Settings reads one snapshot of the config table and never fails: a missing
// key, a read error or an unparseable/non-positive/out-of-range number falls
// back to its default. A zero diff threshold falls back too, since 0 would keep
// every frame and defeat the dedupe filter, and one above 64 for the mirror-image
// reason.
func (s *Service) Settings() Settings {
	values := s.configValues()
	return Settings{
		Provider: providerSetting(values),

		OllamaURL:   stringSetting(values, KeyOllamaURL, DefaultOllamaURL),
		OllamaModel: stringSetting(values, KeyOllamaModel, DefaultOllamaModel),

		OpenAIURL:    stringSetting(values, KeyOpenAIURL, DefaultOpenAIURL),
		OpenAIModel:  stringSetting(values, KeyOpenAIModel, DefaultOpenAIModel),
		OpenAIAPIKey: stringSetting(values, KeyOpenAIAPIKey, DefaultOpenAIAPIKey),

		AnthropicURL:    stringSetting(values, KeyAnthropicURL, DefaultAnthropicURL),
		AnthropicModel:  stringSetting(values, KeyAnthropicModel, DefaultAnthropicModel),
		AnthropicAPIKey: stringSetting(values, KeyAnthropicAPIKey, DefaultAnthropicAPIKey),

		RefineProvider: refineProviderSetting(values),

		RefineOllamaURL:   stringSetting(values, KeyRefineOllamaURL, DefaultOllamaURL),
		RefineOllamaModel: stringSetting(values, KeyRefineOllamaModel, DefaultOllamaModel),

		RefineOpenAIURL:    stringSetting(values, KeyRefineOpenAIURL, DefaultOpenAIURL),
		RefineOpenAIModel:  stringSetting(values, KeyRefineOpenAIModel, DefaultOpenAIModel),
		RefineOpenAIAPIKey: stringSetting(values, KeyRefineOpenAIAPIKey, DefaultOpenAIAPIKey),

		RefineAnthropicURL:    stringSetting(values, KeyRefineAnthropicURL, DefaultAnthropicURL),
		RefineAnthropicModel:  stringSetting(values, KeyRefineAnthropicModel, DefaultAnthropicModel),
		RefineAnthropicAPIKey: stringSetting(values, KeyRefineAnthropicAPIKey, DefaultAnthropicAPIKey),

		FrameInterval: shiftedIntSetting(values, KeyFrameInterval, defaultFrameInterval, FrameIntervalShift),
		DiffThreshold: intSetting(values, KeyDiffThreshold, defaultDiffThreshold, MaxDiffThreshold),
		MaxFrames:     intSetting(values, KeyMaxFrames, defaultMaxFrames, MaxFramesLimit),
	}
}

// configValues reads the whole config table once. A failed read leaves the map
// empty, so every lookup takes its default uniformly instead of failing Settings.
func (s *Service) configValues() map[string]string {
	configs, _, err := s.configSvc.List(0, 0)
	if err != nil {
		log.Printf("[ai] 读取配置表失败, 全部回落默认值: %v", err)
		return nil
	}
	values := make(map[string]string, len(configs))
	for _, cfg := range configs {
		values[cfg.ConfigName] = cfg.ConfigValue
	}
	return values
}

// providerSetting 读 ai_provider：封闭枚举，未知值（含空串、大小写漂移）
// 与 intSetting 的非法数同形——记一行日志并回落 ollama，绝不把非法值
// 传给分派开关。
func providerSetting(values map[string]string) string {
	raw := stringSetting(values, KeyProvider, DefaultProvider)
	switch raw {
	case ProviderOllama, ProviderOpenAI, ProviderAnthropic:
		return raw
	}
	log.Printf("[ai] config %s = %q, fallback to %s", KeyProvider, raw, DefaultProvider)
	return DefaultProvider
}

// refineProviderSetting 读 ai_refine_provider：封闭枚举 = Provider* 三值加
// off，非法值与 providerSetting 同形——记一行日志并回落 off（默认即单段，
// 非法值绝不启用整理）。
func refineProviderSetting(values map[string]string) string {
	raw := stringSetting(values, KeyRefineProvider, DefaultRefineProvider)
	switch raw {
	case RefineOff, ProviderOllama, ProviderOpenAI, ProviderAnthropic:
		return raw
	}
	log.Printf("[ai] config %s = %q, fallback to %s", KeyRefineProvider, raw, DefaultRefineProvider)
	return DefaultRefineProvider
}

// RefineEnabled is the stage-two switch: a non-off provider means an endpoint
// was chosen, because the read side keeps the enum closed.
func RefineEnabled(settings Settings) bool {
	return settings.RefineProvider != RefineOff
}

// checkRefineModel 镜像 checkProviderModel，管整理端点：off 无模型可要求；
// 已选端点的模型名为空是配置错误，任务必须报错而不是静默回落单段。
func checkRefineModel(settings Settings) error {
	if settings.RefineProvider == RefineOff {
		return nil
	}
	return checkEndpoint(settings.refineEndpoint())
}

func stringSetting(values map[string]string, key string, def string) string {
	if value, ok := values[key]; ok {
		return value
	}
	return def
}

// intSetting reads a positive int that must not exceed upperBound. Anything
// else - missing key, read error, unparseable text, non-positive or out-of-range
// number - is unusable and takes the same logged fallback to def, so no caller
// has to remember which out-of-range direction clamps and which falls back.
func intSetting(values map[string]string, key string, def int, upperBound int) int {
	raw, ok := values[key]
	if !ok {
		return def
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 || value > upperBound {
		log.Printf("[ai] config %s = %q, fallback to %d", key, raw, def)
		return def
	}
	return value
}

// shiftedIntSetting reads a fixed-point integer wire and returns its display
// value (n / 10^shift). A missing key, a read error, an unparseable wire
// (including a legacy decimal like "0.5") or a non-positive value is unusable
// and takes the same logged fallback as intSetting: no caller has to remember
// which direction clamps and which falls back.
func shiftedIntSetting(values map[string]string, key string, def float64, shift int) float64 {
	raw, ok := values[key]
	if !ok {
		return def
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		log.Printf("[ai] config %s = %q, fallback to %v", key, raw, def)
		return def
	}
	return float64(value) / math.Pow(10, float64(shift))
}
