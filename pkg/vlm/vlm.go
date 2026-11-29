// Package vlm holds minimal chat-completion clients for vision/language
// models behind one transport contract: send a prompt plus zero or more
// encoded images, get the model's raw text answer back. It speaks Ollama's
// /api/chat, the OpenAI-compatible /chat/completions, and the Anthropic
// /v1/messages wire formats.
//
// The package is deliberately unaware of what the answer means: no parsing, no
// trimming, no validation. Callers decide that. Errors are neutral technical
// values — sentinel errors and typed errors — so a service layer can word them
// for its own users.
package vlm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	// DefaultTimeout bounds one call: loading a model onto the GPU can queue a
	// call behind somebody else's for minutes, but never longer than this.
	DefaultTimeout = 180 * time.Second
	// DefaultMaxTokens caps one answer so a long JSON document is not
	// truncated mid-array by a provider's own low default.
	DefaultMaxTokens = 4096
	// DefaultAnthropicVersion is the Messages API wire version.
	DefaultAnthropicVersion = "2023-06-01"

	// bodyLimit caps how much of a response body is read into memory. An answer
	// is a few kilobytes of JSON, so anything larger means the URL points at
	// something that is not the model service.
	bodyLimit = 4 << 20
	// bodySnippetRunes is how much of a failed response body is quoted in an
	// error, enough for the service's own explanation without pasting a page.
	bodySnippetRunes = 200
)

// JSONMode says when a provider should be asked for a JSON response. Providers
// that have no such switch ignore it.
type JSONMode int

const (
	// JSONModeOff never asks for JSON.
	JSONModeOff JSONMode = iota
	// JSONModeAlways asks for JSON on every call.
	JSONModeAlways
	// JSONModeTextOnly asks for JSON only when the call carries no images: some
	// providers reject a JSON response format next to image input.
	JSONModeTextOnly
)

// Client is one configured model endpoint.
type Client interface {
	Complete(ctx context.Context, prompt string, images [][]byte) (string, error)
}

// Errors callers can match with errors.Is.
var (
	ErrMissingModel   = errors.New("vlm: model name is required")
	ErrMissingBaseURL = errors.New("vlm: base URL is required")
	ErrEmptyResponse  = errors.New("vlm: model returned empty content")
)

// HTTPStatusError reports a non-2xx answer. Body is the response body as read,
// up to bodyLimit.
type HTTPStatusError struct {
	Provider   string
	StatusCode int
	Body       []byte
}

func (e *HTTPStatusError) Error() string {
	return fmt.Sprintf("%s returned status %d: %s", e.Provider, e.StatusCode, Snippet(e.Body))
}

// DecodeError reports a 2xx answer whose body is not the provider's documented
// envelope. Body is kept for diagnosis.
type DecodeError struct {
	Provider string
	Err      error
	Body     []byte
}

func (e *DecodeError) Error() string {
	return fmt.Sprintf("%s response could not be decoded: %v, body: %s", e.Provider, e.Err, Snippet(e.Body))
}

func (e *DecodeError) Unwrap() error { return e.Err }

// Operation names in OpError.
const (
	OpEncode = "encode"
	OpCreate = "create"
	OpSend   = "send"
	OpRead   = "read"
)

// OpError reports transport-level trouble around one request.
type OpError struct {
	Provider string
	Op       string
	Err      error
}

func (e *OpError) Error() string {
	return fmt.Sprintf("%s %s failed: %v", e.Provider, e.Op, e.Err)
}

func (e *OpError) Unwrap() error { return e.Err }

// clientConfig is the shared option set every provider reads.
type clientConfig struct {
	timeout          time.Duration
	maxTokens        int
	httpClient       *http.Client
	jsonMode         JSONMode
	anthropicVersion string
}

// Option customises one client at construction.
type Option func(*clientConfig)

// WithTimeout sets the per-call deadline. Zero or negative keeps the default.
func WithTimeout(d time.Duration) Option {
	return func(c *clientConfig) {
		if d > 0 {
			c.timeout = d
		}
	}
}

// WithMaxTokens sets the answer length ceiling. Zero or negative keeps the
// default.
func WithMaxTokens(n int) Option {
	return func(c *clientConfig) {
		if n > 0 {
			c.maxTokens = n
		}
	}
}

// WithHTTPClient replaces the HTTP client, for tests or for a tuned transport.
func WithHTTPClient(client *http.Client) Option {
	return func(c *clientConfig) {
		if client != nil {
			c.httpClient = client
		}
	}
}

// WithJSONMode selects when JSON output is requested. The default is
// JSONModeAlways.
func WithJSONMode(mode JSONMode) Option {
	return func(c *clientConfig) { c.jsonMode = mode }
}

// WithAnthropicVersion overrides the anthropic-version header.
func WithAnthropicVersion(version string) Option {
	return func(c *clientConfig) {
		if version != "" {
			c.anthropicVersion = version
		}
	}
}

func newClientConfig(opts []Option) clientConfig {
	cfg := clientConfig{
		timeout:          DefaultTimeout,
		maxTokens:        DefaultMaxTokens,
		jsonMode:         JSONModeAlways,
		anthropicVersion: DefaultAnthropicVersion,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if cfg.httpClient == nil {
		cfg.httpClient = &http.Client{Timeout: cfg.timeout}
	}
	return cfg
}

// wantsJSON applies the shared JSONMode rule to one call.
func (c clientConfig) wantsJSON(imageCount int) bool {
	switch c.jsonMode {
	case JSONModeAlways:
		return true
	case JSONModeTextOnly:
		return imageCount == 0
	default:
		return false
	}
}

// completeJSON runs the transport half every provider shares: validate the
// endpoint, encode the provider's request, apply the call deadline, POST it,
// and decode the provider's answer envelope. A provider only builds its wire
// request, sets its auth headers, and extracts the answer.
func completeJSON(ctx context.Context, cfg clientConfig, baseURL, model, path string, payload, reply any, headers map[string]string, provider string) error {
	if model == "" {
		return ErrMissingModel
	}
	if baseURL == "" {
		return ErrMissingBaseURL
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return &OpError{Provider: provider, Op: OpEncode, Err: err}
	}

	// One deadline shared by the caller's context and the internal ceiling: the
	// shorter of the two fires.
	ctx, cancel := context.WithTimeout(ctx, cfg.timeout)
	defer cancel()

	data, err := postJSON(ctx, cfg.httpClient, baseURL+path, body, headers, provider)
	if err != nil {
		return err
	}
	return decodeJSON(data, reply, provider)
}

// postJSON sends one JSON POST and returns the body of a 2xx answer.
// Content-Type is set here; headers carries provider-specific extras (auth).
// The caller wraps ctx with its own deadline before calling.
func postJSON(ctx context.Context, httpClient *http.Client, url string, body []byte, headers map[string]string, provider string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, &OpError{Provider: provider, Op: OpCreate, Err: err}
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, &OpError{Provider: provider, Op: OpSend, Err: err}
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, bodyLimit))
	if err != nil {
		return nil, &OpError{Provider: provider, Op: OpRead, Err: err}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &HTTPStatusError{Provider: provider, StatusCode: resp.StatusCode, Body: data}
	}
	return data, nil
}

// decodeJSON turns one answer body into the provider's envelope.
func decodeJSON(data []byte, reply any, provider string) error {
	if err := json.Unmarshal(data, reply); err != nil {
		return &DecodeError{Provider: provider, Err: err, Body: data}
	}
	return nil
}

// Snippet trims a response body for an error message: the leading
// bodySnippetRunes characters, cut on a rune boundary so a Chinese message
// cannot end in half a character, with an ellipsis when text was dropped.
func Snippet(body []byte) string {
	text := strings.TrimSpace(string(body))
	runes := []rune(text)
	if len(runes) <= bodySnippetRunes {
		return text
	}
	return string(runes[:bodySnippetRunes]) + "…"
}
