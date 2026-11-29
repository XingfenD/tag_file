package vlm

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
)

// ollamaClient speaks one Ollama deployment's /api/chat.
type ollamaClient struct {
	baseURL string
	model   string
	cfg     clientConfig
}

// NewOllama returns a client for one Ollama server. baseURL is the configured
// root ("http://127.0.0.1:11434"), with or without a trailing slash.
func NewOllama(baseURL, model string, opts ...Option) Client {
	return &ollamaClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		model:   model,
		cfg:     newClientConfig(opts),
	}
}

// Complete posts one chat request carrying the prompt and every image
// base64-encoded, and returns message.content exactly as the model wrote it.
func (c *ollamaClient) Complete(ctx context.Context, prompt string, images [][]byte) (string, error) {
	if c.model == "" {
		return "", ErrMissingModel
	}
	if c.baseURL == "" {
		return "", ErrMissingBaseURL
	}

	encoded := make([]string, 0, len(images))
	for _, image := range images {
		// Plain base64: Ollama rejects the "data:image/jpeg;base64," prefix a
		// browser style payload would carry.
		encoded = append(encoded, base64.StdEncoding.EncodeToString(image))
	}

	request := ollamaChatRequest{
		Model: c.model,
		Messages: []ollamaChatMessage{{
			Role:    "user",
			Content: prompt,
			Images:  encoded,
		}},
		Stream:  false,
		Options: ollamaOptions{NumPredict: c.cfg.maxTokens},
	}
	if c.cfg.wantsJSON(len(images)) {
		request.Format = "json"
	}

	body, err := json.Marshal(request)
	if err != nil {
		return "", &OpError{Provider: "Ollama", Op: OpEncode, Err: err}
	}

	// One deadline shared by the caller's context and the internal ceiling: the
	// shorter of the two fires.
	ctx, cancel := context.WithTimeout(ctx, c.cfg.timeout)
	defer cancel()

	data, err := postJSON(ctx, c.cfg.httpClient, c.baseURL+"/api/chat", body, nil, "Ollama")
	if err != nil {
		return "", err
	}

	var reply ollamaChatResponse
	if err := decodeJSON(data, &reply, "Ollama"); err != nil {
		return "", err
	}
	// A model that answers nothing is a failure, not a successful run with zero
	// output.
	if reply.Message.Content == "" {
		return "", ErrEmptyResponse
	}
	return reply.Message.Content, nil
}

// The structs below are the wire format of /api/chat and stay unexported.
type ollamaChatRequest struct {
	Model    string              `json:"model"`
	Messages []ollamaChatMessage `json:"messages"`
	Stream   bool                `json:"stream"`
	Format   string              `json:"format,omitempty"`
	Options  ollamaOptions       `json:"options"`
}

type ollamaOptions struct {
	NumPredict int `json:"num_predict"`
}

type ollamaChatMessage struct {
	Role    string   `json:"role"`
	Content string   `json:"content"`
	Images  []string `json:"images"`
}

type ollamaChatResponse struct {
	Message struct {
		Content string `json:"content"`
	} `json:"message"`
}
