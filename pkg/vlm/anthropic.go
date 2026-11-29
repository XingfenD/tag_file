package vlm

import (
	"context"
	"encoding/base64"
	"net/http"
	"strings"
)

// anthropicClient speaks the Anthropic Messages API.
type anthropicClient struct {
	baseURL string
	model   string
	apiKey  string
	cfg     clientConfig
}

// NewAnthropic returns a client for the Anthropic Messages API. baseURL is the
// configured root ("https://api.anthropic.com"), with or without a trailing
// slash; the client appends /v1/messages. An empty apiKey sends no x-api-key
// header at all, while the anthropic-version header is sent either way.
func NewAnthropic(baseURL, model, apiKey string, opts ...Option) Client {
	return &anthropicClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		model:   model,
		apiKey:  apiKey,
		cfg:     newClientConfig(opts),
	}
}

// Complete posts one message carrying every image as a base64 block followed
// by the prompt as the last text block, and returns the concatenation of the
// answer's text blocks, in order, exactly as the model wrote them.
func (c *anthropicClient) Complete(ctx context.Context, prompt string, images [][]byte) (string, error) {
	// content is always an array of blocks, even with no frames: a nil block
	// slice would marshal as "content": null. The images come first in frame
	// order and the prompt is the LAST text block.
	blocks := make([]anthropicContentBlock, 0, len(images)+1)
	for _, image := range images {
		// The MIME type is sniffed per image (http.DetectContentType reads the
		// magic bytes): labeling a PNG frame image/jpeg is what a hardcoded type
		// would do, and the API rejects the mismatch.
		blocks = append(blocks, anthropicContentBlock{
			Type: "image",
			Source: &anthropicImageSource{
				Type:      "base64",
				MediaType: http.DetectContentType(image),
				Data:      base64.StdEncoding.EncodeToString(image),
			},
		})
	}
	blocks = append(blocks, anthropicContentBlock{Type: "text", Text: prompt})

	request := anthropicRequest{
		Model:     c.model,
		MaxTokens: c.cfg.maxTokens,
		Messages: []anthropicMessage{{
			Role:    "user",
			Content: blocks,
		}},
	}

	headers := map[string]string{"anthropic-version": c.cfg.anthropicVersion}
	if c.apiKey != "" {
		headers["x-api-key"] = c.apiKey
	}

	// No stream field: the API defaults to non-streaming, which is all a
	// recognition worker needs.
	var reply anthropicResponse
	if err := completeJSON(ctx, c.cfg, c.baseURL, c.model, "/v1/messages", request, &reply, headers, "Anthropic"); err != nil {
		return "", err
	}
	// An answer is the concatenation of its text blocks and nothing else: a
	// tool_use block's fields must not leak into the caller's payload.
	var sb strings.Builder
	for _, block := range reply.Content {
		if block.Type == "text" {
			sb.WriteString(block.Text)
		}
	}
	if sb.Len() == 0 {
		return "", ErrEmptyResponse
	}
	return sb.String(), nil
}

// The structs below are the wire format of /v1/messages and stay unexported.
// The omitempty tags keep a text block from carrying "source": null and an
// image block from carrying "text": "".
type anthropicRequest struct {
	Model     string             `json:"model"`
	MaxTokens int                `json:"max_tokens"`
	Messages  []anthropicMessage `json:"messages"`
}

type anthropicMessage struct {
	Role    string                  `json:"role"`
	Content []anthropicContentBlock `json:"content"`
}

type anthropicContentBlock struct {
	Type   string                `json:"type"`
	Source *anthropicImageSource `json:"source,omitempty"`
	Text   string                `json:"text,omitempty"`
}

type anthropicImageSource struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type"`
	Data      string `json:"data"`
}

type anthropicResponse struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
}
