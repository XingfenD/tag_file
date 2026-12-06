package ai

import (
	"fmt"
	"log"
	"math"
	"strconv"
)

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

const (
	ProviderOllama    = "ollama"
	ProviderOpenAI    = "openai"
	ProviderAnthropic = "anthropic"
)

// RefineOff is the extra member of the ai_refine_provider enum that disables
// stage two.
const RefineOff = "off"

// Default values as stored in the config table: config.Service.SeedDefaults
// seeds a fresh database from these and Settings falls back to them, so the two
// can never disagree.
const (
	DefaultProvider = ProviderOllama

	DefaultRefineProvider = RefineOff

	DefaultOllamaURL       = "http://127.0.0.1:11434"
	DefaultOllamaModel     = ""
	DefaultOpenAIURL       = "https://api.openai.com/v1"
	DefaultOpenAIModel     = ""
	DefaultOpenAIAPIKey    = ""
	DefaultAnthropicURL    = "https://api.anthropic.com"
	DefaultAnthropicModel  = ""
	DefaultAnthropicAPIKey = ""

	DefaultFrameInterval = "10" // fixed-point wire: 10 means 1.0s at Shift=1
	DefaultDiffThreshold = "10"
	DefaultMaxFrames     = "10"
)

// FrameIntervalShift is the fixed-point decimal shift for ai_frame_interval:
// the stored wire is an integer n meaning n / 10^FrameIntervalShift seconds.
const FrameIntervalShift = 1

// Numeric setting bounds shared by runtime fallback and configschema validation:
// MaxFramesLimit prevents unbounded ffmpeg frame extraction; MaxDiffThreshold
// matches the 64-bit dHash width.
const (
	MaxFramesLimit   = 200
	MaxDiffThreshold = 64
)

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

type Endpoint struct {
	URL    string
	Model  string
	APIKey string
}

type StageConfig struct {
	Provider  string
	Ollama    Endpoint
	OpenAI    Endpoint
	Anthropic Endpoint
}

type Settings struct {
	Vision StageConfig
	Refine StageConfig

	FrameInterval float64
	DiffThreshold int
	MaxFrames     int
}

func (sc StageConfig) endpoint(stage string) EndpointConfig {
	provider := sc.Provider
	if provider != ProviderOpenAI && provider != ProviderAnthropic {
		provider = ProviderOllama
	}
	e := sc.pick()
	return EndpointConfig{Provider: provider, URL: e.URL, Model: e.Model, APIKey: e.APIKey, stage: stage}
}

func (sc StageConfig) pick() Endpoint {
	switch sc.Provider {
	case ProviderOpenAI:
		return sc.OpenAI
	case ProviderAnthropic:
		return sc.Anthropic
	}
	return sc.Ollama
}

func (s Settings) visionEndpoint() EndpointConfig {
	return s.Vision.endpoint("")
}

// The off guard lives at RefineEnabled/checkRefineModel, never here.
func (s Settings) refineEndpoint() EndpointConfig {
	return s.Refine.endpoint("整理端点的")
}

// Settings reads one snapshot of the config table and never fails: a missing
// key, a read error or an unparseable/non-positive/out-of-range number falls
// back to its default, e.g. a diff threshold of 0 or above 64 defeats the dedupe filter.
func (s *Service) Settings() Settings {
	values := s.configValues()
	return Settings{
		Vision: StageConfig{
			Provider: providerSetting(values),
			Ollama:   Endpoint{URL: stringSetting(values, KeyOllamaURL, DefaultOllamaURL), Model: stringSetting(values, KeyOllamaModel, DefaultOllamaModel)},
			OpenAI: Endpoint{
				URL:    stringSetting(values, KeyOpenAIURL, DefaultOpenAIURL),
				Model:  stringSetting(values, KeyOpenAIModel, DefaultOpenAIModel),
				APIKey: stringSetting(values, KeyOpenAIAPIKey, DefaultOpenAIAPIKey),
			},
			Anthropic: Endpoint{
				URL:    stringSetting(values, KeyAnthropicURL, DefaultAnthropicURL),
				Model:  stringSetting(values, KeyAnthropicModel, DefaultAnthropicModel),
				APIKey: stringSetting(values, KeyAnthropicAPIKey, DefaultAnthropicAPIKey),
			},
		},
		Refine: StageConfig{
			Provider: refineProviderSetting(values),
			Ollama:   Endpoint{URL: stringSetting(values, KeyRefineOllamaURL, DefaultOllamaURL), Model: stringSetting(values, KeyRefineOllamaModel, DefaultOllamaModel)},
			OpenAI: Endpoint{
				URL:    stringSetting(values, KeyRefineOpenAIURL, DefaultOpenAIURL),
				Model:  stringSetting(values, KeyRefineOpenAIModel, DefaultOpenAIModel),
				APIKey: stringSetting(values, KeyRefineOpenAIAPIKey, DefaultOpenAIAPIKey),
			},
			Anthropic: Endpoint{
				URL:    stringSetting(values, KeyRefineAnthropicURL, DefaultAnthropicURL),
				Model:  stringSetting(values, KeyRefineAnthropicModel, DefaultAnthropicModel),
				APIKey: stringSetting(values, KeyRefineAnthropicAPIKey, DefaultAnthropicAPIKey),
			},
		},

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

// providerSetting reads ai_provider as a closed enum; an unknown value logs one
// line and falls back to ollama rather than reaching the dispatch switch.
func providerSetting(values map[string]string) string {
	raw := stringSetting(values, KeyProvider, DefaultProvider)
	switch raw {
	case ProviderOllama, ProviderOpenAI, ProviderAnthropic:
		return raw
	}
	log.Printf("[ai] config %s = %q, fallback to %s", KeyProvider, raw, DefaultProvider)
	return DefaultProvider
}

// refineProviderSetting reads ai_refine_provider as a closed enum (Provider*
// plus off); an invalid value logs one line and falls back to off, so it can
// never enable stage two.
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
	return settings.Refine.Provider != RefineOff
}

// checkRefineModel validates the refine endpoint: off requires no model, and
// an empty model on a chosen provider is a config error, not a silent fallback.
func checkRefineModel(settings Settings) error {
	if settings.Refine.Provider == RefineOff {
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
// value (n / 10^shift).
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
