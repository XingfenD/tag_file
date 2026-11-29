package ai

import (
	"github.com/XingfenD/tag_file/pkg/vlm"
)

// NewAnthropicClient returns the vision client for the Anthropic Messages API.
// baseURL is the configured root ("https://api.anthropic.com"), with or without
// a trailing slash; the client appends /v1/messages. An empty apiKey sends no
// x-api-key header at all, while the anthropic-version header is sent either
// way.
func NewAnthropicClient(baseURL, model, apiKey string) VisionClient {
	return &providerClient{
		provider: "Anthropic",
		inner:    vlm.NewAnthropic(baseURL, model, apiKey),
	}
}
