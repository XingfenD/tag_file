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
// jsonMode is the transport's response_format policy: JSONModeTextOnly omits it
// on image-bearing calls and keeps it for text-only ones, JSONModeAlways sends
// it on every call, and JSONModeOff never sends it.
func NewOpenAIClient(baseURL, model, apiKey string, jsonMode vlm.JSONMode) VisionClient {
	return &providerClient{
		provider: "OpenAI",
		inner:    vlm.NewOpenAI(baseURL, model, apiKey, vlm.WithJSONMode(jsonMode)),
	}
}
