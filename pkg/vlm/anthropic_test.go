package vlm_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/XingfenD/tag_file/pkg/vlm"
)

type anthropicRequest struct {
	Model     string `json:"model"`
	MaxTokens int    `json:"max_tokens"`
	Messages  []struct {
		Role    string `json:"role"`
		Content []struct {
			Type   string `json:"type"`
			Text   string `json:"text"`
			Source struct {
				Type      string `json:"type"`
				MediaType string `json:"media_type"`
				Data      string `json:"data"`
			} `json:"source"`
		} `json:"content"`
	} `json:"messages"`
}

func TestAnthropicClient_SendsImagesThenPrompt(t *testing.T) {
	var gotMethod, gotPath, gotContentType, gotKey, gotVersion string
	var gotReq anthropicRequest

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		gotContentType = r.Header.Get("Content-Type")
		gotKey, gotVersion = r.Header.Get("x-api-key"), r.Header.Get("anthropic-version")
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		if err := json.Unmarshal(body, &gotReq); err != nil {
			t.Errorf("request body is not valid JSON (%s): %v", body, err)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"content":[{"type":"text","text":"{\"tags\":[]}"}]}`)
	}))
	defer srv.Close()

	png := pngBytes(t)
	client := vlm.NewAnthropic(srv.URL+"/", "claude-sonnet-4-5", "sk-ant-test")
	prompt := `请为这张图挑标签,分类名固定为 "动物"`
	content, err := client.Complete(context.Background(), prompt, [][]byte{jpegBytes, png})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if content != `{"tags":[]}` {
		t.Errorf("Complete returned %q, want verbatim JSON", content)
	}
	if gotMethod != http.MethodPost || gotPath != "/v1/messages" {
		t.Errorf("request %s %s, want POST /v1/messages", gotMethod, gotPath)
	}
	if gotContentType != "application/json" || gotKey != "sk-ant-test" || gotVersion != "2023-06-01" {
		t.Errorf("headers ct=%q key=%q version=%q", gotContentType, gotKey, gotVersion)
	}
	if gotReq.Model != "claude-sonnet-4-5" || gotReq.MaxTokens != 4096 {
		t.Errorf("model=%q max_tokens=%d", gotReq.Model, gotReq.MaxTokens)
	}
	if len(gotReq.Messages) != 1 || gotReq.Messages[0].Role != "user" {
		t.Fatalf("messages = %+v, want 1 user message", gotReq.Messages)
	}
	blocks := gotReq.Messages[0].Content
	if len(blocks) != 3 {
		t.Fatalf("content has %d blocks, want 3: %+v", len(blocks), blocks)
	}
	wantMedia := []string{"image/jpeg", "image/png"}
	wantData := []string{
		base64.StdEncoding.EncodeToString(jpegBytes),
		base64.StdEncoding.EncodeToString(png),
	}
	for i := range wantMedia {
		b := blocks[i]
		if b.Type != "image" || b.Source.Type != "base64" ||
			b.Source.MediaType != wantMedia[i] || b.Source.Data != wantData[i] {
			t.Errorf("blocks[%d] = %+v, want base64 %s", i, b, wantMedia[i])
		}
	}
	if last := blocks[2]; last.Type != "text" || last.Text != prompt {
		t.Errorf("blocks[2] = %+v, want prompt last", last)
	}
}

func TestAnthropicClient_JoinsTextBlocks(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"content":[{"type":"text","text":"{\"tags\":"},{"type":"tool_use","text":"IGNORED"},{"type":"text","text":"[]}"}]}`)
	}))
	defer srv.Close()

	content, err := vlm.NewAnthropic(srv.URL, "m", "k").Complete(context.Background(), "p", [][]byte{{1}})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if content != `{"tags":[]}` {
		t.Errorf("Complete = %q, want text blocks joined without tool_use", content)
	}
}

func TestAnthropicClient_NoAPIKeyHeaderWithoutKey(t *testing.T) {
	var gotKey, gotVersion string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey, gotVersion = r.Header.Get("x-api-key"), r.Header.Get("anthropic-version")
		fmt.Fprint(w, `{"content":[{"type":"text","text":"{}"}]}`)
	}))
	defer srv.Close()

	content, err := vlm.NewAnthropic(srv.URL, "m", "").Complete(context.Background(), "p", [][]byte{{1}})
	if err != nil || content != "{}" {
		t.Fatalf("Complete = (%q, %v), want ({}, nil)", content, err)
	}
	if gotKey != "" {
		t.Errorf("x-api-key = %q, want empty", gotKey)
	}
	if gotVersion != "2023-06-01" {
		t.Errorf("anthropic-version = %q, want 2023-06-01", gotVersion)
	}
}

func TestAnthropicClient_VersionOption(t *testing.T) {
	var gotVersion string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotVersion = r.Header.Get("anthropic-version")
		fmt.Fprint(w, `{"content":[{"type":"text","text":"{}"}]}`)
	}))
	defer srv.Close()

	if _, err := vlm.NewAnthropic(srv.URL, "m", "k", vlm.WithAnthropicVersion("2024-01-01")).Complete(context.Background(), "p", nil); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if gotVersion != "2024-01-01" {
		t.Errorf("anthropic-version = %q, want 2024-01-01", gotVersion)
	}
}

func TestAnthropicClient_EmptyImageListSendsTextOnly(t *testing.T) {
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotBody, _ = io.ReadAll(r.Body)
		fmt.Fprint(w, `{"content":[{"type":"text","text":"{\"tags\":[]}"}]}`)
	}))
	defer srv.Close()

	content, err := vlm.NewAnthropic(srv.URL, "m", "k").Complete(context.Background(), "p", nil)
	if err != nil || content != `{"tags":[]}` {
		t.Fatalf("Complete = (%q, %v)", content, err)
	}

	var got anthropicRequest
	if err := json.Unmarshal(gotBody, &got); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	if len(got.Messages) != 1 || len(got.Messages[0].Content) != 1 || got.Messages[0].Content[0].Type != "text" {
		t.Fatalf("messages = %+v, want 1 text-only block", got.Messages)
	}
}
