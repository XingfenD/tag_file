package ai

import (
	"fmt"

	"github.com/XingfenD/tag_file/pkg/vlm"
)

// EndpointConfig is one stage's view of a configured provider endpoint: the
// flat per-provider fields gathered by Settings.visionEndpoint or
// Settings.refineEndpoint, so every seam downstream reads the same struct
// regardless of which stage it serves.
type EndpointConfig struct {
	Provider string
	URL      string
	Model    string
	APIKey   string

	// stage prefixes the empty-model error for the second pipeline stage,
	// naming 整理端点; the vision stage leaves it empty.
	stage string
}

// providerSpec is one provider's entry in the registry: the user-facing label
// and the constructor that turns an endpoint into its client. jsonMode is the
// transport-level JSON policy for this endpoint; providers without such a
// switch ignore it.
type providerSpec struct {
	label     string
	newClient func(e EndpointConfig, jsonMode vlm.JSONMode) VisionClient
}

// providerRegistry is the single source of provider identity: label, client
// construction, and the empty-model check all read it, so registering a
// provider is one map entry.
var providerRegistry = map[string]providerSpec{
	ProviderOpenAI: {
		label: "OpenAI",
		newClient: func(e EndpointConfig, jsonMode vlm.JSONMode) VisionClient {
			return &providerClient{
				provider: "OpenAI",
				inner:    vlm.NewOpenAI(e.URL, e.Model, e.APIKey, vlm.WithJSONMode(jsonMode)),
			}
		},
	},
	ProviderAnthropic: {
		label: "Anthropic",
		newClient: func(e EndpointConfig, _ vlm.JSONMode) VisionClient {
			return &providerClient{
				provider: "Anthropic",
				inner:    vlm.NewAnthropic(e.URL, e.Model, e.APIKey),
			}
		},
	},
	ProviderOllama: {
		label: "Ollama",
		newClient: func(e EndpointConfig, _ vlm.JSONMode) VisionClient {
			return &providerClient{
				provider: "Ollama",
				inner:    vlm.NewOllama(e.URL, e.Model),
			}
		},
	},
}

// NewOpenAIClient returns the vision client for one OpenAI-compatible server.
// An empty apiKey sends no Authorization header at all, which is what local
// servers that need no auth expect. jsonMode is the transport's response_format
// policy: JSONModeTextOnly omits it on image-bearing calls and keeps it for
// text-only ones, JSONModeAlways sends it on every call, and JSONModeOff never
// sends it.
func NewOpenAIClient(baseURL, model, apiKey string, jsonMode vlm.JSONMode) VisionClient {
	return buildClient(EndpointConfig{Provider: ProviderOpenAI, URL: baseURL, Model: model, APIKey: apiKey}, jsonMode)
}

// NewAnthropicClient returns the vision client for the Anthropic Messages API.
// An empty apiKey sends no x-api-key header at all, while the anthropic-version
// header is sent either way.
func NewAnthropicClient(baseURL, model, apiKey string) VisionClient {
	return buildClient(EndpointConfig{Provider: ProviderAnthropic, URL: baseURL, Model: model, APIKey: apiKey}, vlm.JSONModeAlways)
}

// NewOllamaClient returns the vision client for one Ollama server. Neither
// value is read from config here: the caller passes both in, so a task keeps
// using the settings that were in force when it was submitted.
func NewOllamaClient(baseURL, model string) VisionClient {
	return buildClient(EndpointConfig{Provider: ProviderOllama, URL: baseURL, Model: model}, vlm.JSONModeAlways)
}

// resolveSpec is the ONLY fallback-to-ollama site: an unknown provider value
// lands on the Ollama entry, mirroring the closed read-side enums.
func resolveSpec(provider string) providerSpec {
	if spec, ok := providerRegistry[provider]; ok {
		return spec
	}
	return providerRegistry[ProviderOllama]
}

// providerLabel names the provider in user-facing config errors.
func providerLabel(provider string) string {
	return resolveSpec(provider).label
}

// checkEndpoint reports a missing model name as the config error it is. It runs
// BEFORE the Client seam so a missing model is never papered over by an injected
// client (TestWorker_EmptyModelConfigFails).
func checkEndpoint(e EndpointConfig) error {
	if e.Model == "" {
		return fmt.Errorf("未配置%s %s 模型名, 请先在配置页填写", e.stage, providerLabel(e.Provider))
	}
	return nil
}

// checkProviderModel reports the active vision provider's missing model name.
func checkProviderModel(settings Settings) error {
	return checkEndpoint(settings.visionEndpoint())
}

// buildClient constructs the client for one endpoint. Called per task, so a
// config edit takes effect on the next run without a restart. jsonMode is the
// OpenAI response_format policy; the other providers ignore it.
func buildClient(e EndpointConfig, jsonMode vlm.JSONMode) VisionClient {
	return resolveSpec(e.Provider).newClient(e, jsonMode)
}

// visionJSONMode maps the refine switch to the transport's JSON policy. With
// refine enabled, a request that carries frames must not ask for a JSON
// response format; the stage-two text calls still do. With it off, every call
// asks for JSON exactly as it always has.
func visionJSONMode(settings Settings) vlm.JSONMode {
	if refineEnabled(settings) {
		return vlm.JSONModeTextOnly
	}
	return vlm.JSONModeAlways
}

// newRefineClient builds the client for the configured refine endpoint. It
// always asks for text-only JSON semantics — this client exists only for stage
// two, whose text-only calls keep the JSON response_format.
func newRefineClient(settings Settings) VisionClient {
	return buildClient(settings.refineEndpoint(), vlm.JSONModeTextOnly)
}

// newVisionClient builds the client for the configured vision endpoint.
func newVisionClient(settings Settings) VisionClient {
	return buildClient(settings.visionEndpoint(), visionJSONMode(settings))
}
