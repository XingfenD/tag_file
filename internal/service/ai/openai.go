package ai

import (
	"github.com/XingfenD/tag_file/pkg/vlm"
)

// NewOpenAIClient returns the vision client for one OpenAI-compatible server.
// baseURL is the configured root already carrying its version prefix
// ("https://api.openai.com/v1"), with or without a trailing slash. An empty
// apiKey sends no Authorization header at all, which is what local servers that
// need no auth expect.
//
// keepJSONFormat is the refine-mode switch: when true a request that carries
// images omits response_format, while text-only calls keep it. When false every
// body is exactly what the client sent before the refine pipeline existed.
func NewOpenAIClient(baseURL, model, apiKey string, keepJSONFormat bool) VisionClient {
	return &providerClient{
		provider: "OpenAI",
		inner:    vlm.NewOpenAI(baseURL, model, apiKey, vlm.WithJSONMode(openAIJSONMode(keepJSONFormat))),
	}
}
