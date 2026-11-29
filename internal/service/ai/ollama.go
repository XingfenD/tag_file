package ai

import (
	"github.com/XingfenD/tag_file/pkg/vlm"
)

// NewOllamaClient returns the vision client for one Ollama server. Neither
// value is read from config here: the caller passes both in, so a task keeps
// using the settings that were in force when it was submitted.
func NewOllamaClient(baseURL, model string) VisionClient {
	return &providerClient{
		provider: "Ollama",
		inner:    vlm.NewOllama(baseURL, model),
	}
}
