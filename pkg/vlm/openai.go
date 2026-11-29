package vlm

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
)

// openAIClient speaks one OpenAI-compatible chat completions deployment.
type openAIClient struct {
	baseURL string
	model   string
	apiKey  string
	cfg     clientConfig
}

// NewOpenAI returns a client for one OpenAI-compatible server. baseURL is the
// configured root already carrying its version prefix
// ("https://api.openai.com/v1"), with or without a trailing slash; the client
// only appends /chat/completions. An empty apiKey sends no Authorization
// header at all, which is what local servers that need no auth expect.
func NewOpenAI(baseURL, model, apiKey string, opts ...Option) Client {
	return &openAIClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		model:   model,
		apiKey:  apiKey,
		cfg:     newClientConfig(opts),
	}
}

// Complete posts one chat completion carrying the prompt and every image as a
// base64 data URI whose MIME type is sniffed from the bytes, and returns the
// first choice's message content exactly as the model wrote it.
func (c *openAIClient) Complete(ctx context.Context, prompt string, images [][]byte) (string, error) {
	if c.model == "" {
		return "", ErrMissingModel
	}
	if c.baseURL == "" {
		return "", ErrMissingBaseURL
	}

	// content is always an array of parts, even with no frames: a nil part slice
	// would marshal as "content": null. The text part comes first and the images
	// follow in frame order.
	parts := make([]openAIContentPart, 0, len(images)+1)
	parts = append(parts, openAIContentPart{Type: "text", Text: prompt})
	for _, image := range images {
		// The MIME type is sniffed per image (http.DetectContentType reads the
		// magic bytes), because a data URI without the right prefix is what JPEG
		// and PNG frames arriving in one request would otherwise be punished for.
		parts = append(parts, openAIContentPart{
			Type: "image_url",
			ImageURL: &openAIImageURL{
				URL: "data:" + http.DetectContentType(image) + ";base64," + base64.StdEncoding.EncodeToString(image),
			},
		})
	}

	request := openAIChatRequest{
		Model: c.model,
		Messages: []openAIChatMessage{{
			Role:    "user",
			Content: parts,
		}},
		Stream:    false,
		MaxTokens: c.cfg.maxTokens,
	}
	if c.cfg.wantsJSON(len(images)) {
		request.ResponseFormat = &openAIResponseFormat{Type: "json_object"}
	}

	body, err := json.Marshal(request)
	if err != nil {
		return "", &OpError{Provider: "OpenAI", Op: OpEncode, Err: err}
	}

	// One deadline shared by the caller's context and the internal ceiling: the
	// shorter of the two fires.
	ctx, cancel := context.WithTimeout(ctx, c.cfg.timeout)
	defer cancel()

	headers := map[string]string{}
	if c.apiKey != "" {
		headers["Authorization"] = "Bearer " + c.apiKey
	}

	data, err := postJSON(ctx, c.cfg.httpClient, c.baseURL+"/chat/completions", body, headers, "OpenAI")
	if err != nil {
		return "", err
	}

	var reply openAIChatResponse
	if err := decodeJSON(data, &reply, "OpenAI"); err != nil {
		return "", err
	}
	// A model that answers nothing is a failure, not a successful run with zero
	// output. A missing choices array is the same shape seen from the envelope.
	if len(reply.Choices) == 0 || reply.Choices[0].Message.Content == "" {
		return "", ErrEmptyResponse
	}
	return reply.Choices[0].Message.Content, nil
}

// The structs below are the wire format of /chat/completions and stay
// unexported. The omitempty tags keep a text part from carrying
// "image_url": null and an image part from carrying "text": "".
type openAIChatRequest struct {
	Model    string              `json:"model"`
	Messages []openAIChatMessage `json:"messages"`
	Stream   bool                `json:"stream"`
	// ResponseFormat is a pointer so JSONModeOff and JSONModeTextOnly can leave
	// the key out of the body: omitempty only fires on nil.
	ResponseFormat *openAIResponseFormat `json:"response_format,omitempty"`
	MaxTokens      int                   `json:"max_tokens"`
}

type openAIResponseFormat struct {
	Type string `json:"type"`
}

type openAIChatMessage struct {
	Role    string              `json:"role"`
	Content []openAIContentPart `json:"content"`
}

type openAIContentPart struct {
	Type     string          `json:"type"`
	Text     string          `json:"text,omitempty"`
	ImageURL *openAIImageURL `json:"image_url,omitempty"`
}

type openAIImageURL struct {
	URL string `json:"url"`
}

type openAIChatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}
