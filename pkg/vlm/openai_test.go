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

type openAIChatRequest struct {
	Model          string `json:"model"`
	Stream         *bool  `json:"stream"`
	ResponseFormat *struct {
		Type string `json:"type"`
	} `json:"response_format"`
	Messages []struct {
		Role    string `json:"role"`
		Content []struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			ImageURL struct {
				URL string `json:"url"`
			} `json:"image_url"`
		} `json:"content"`
	} `json:"messages"`
}

func TestOpenAIClient_SendsPromptAndDataURIImages(t *testing.T) {
	var gotMethod, gotPath, gotContentType, gotAuth string
	var gotReq openAIChatRequest

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		gotContentType, gotAuth = r.Header.Get("Content-Type"), r.Header.Get("Authorization")
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		if err := json.Unmarshal(body, &gotReq); err != nil {
			t.Errorf("request body is not valid JSON (%s): %v", body, err)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"{\"tags\":[]}"}}]}`)
	}))
	defer srv.Close()

	png := pngBytes(t)
	client := vlm.NewOpenAI(srv.URL+"/", "gpt-4o", "sk-test")
	prompt := `请为这张图挑标签,分类名固定为 "动物"`
	content, err := client.Complete(context.Background(), prompt, [][]byte{jpegBytes, png})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if content != `{"tags":[]}` {
		t.Errorf("Complete = %q, want verbatim JSON", content)
	}
	if gotMethod != http.MethodPost || gotPath != "/chat/completions" {
		t.Errorf("request %s %s, want POST /chat/completions", gotMethod, gotPath)
	}
	if gotContentType != "application/json" || gotAuth != "Bearer sk-test" {
		t.Errorf("headers ct=%q auth=%q", gotContentType, gotAuth)
	}
	if gotReq.Model != "gpt-4o" || gotReq.Stream == nil || *gotReq.Stream {
		t.Errorf("model=%q stream=%v", gotReq.Model, gotReq.Stream)
	}
	if gotReq.ResponseFormat == nil || gotReq.ResponseFormat.Type != "json_object" {
		t.Errorf("response_format = %+v, want json_object", gotReq.ResponseFormat)
	}
	if len(gotReq.Messages) != 1 || gotReq.Messages[0].Role != "user" {
		t.Fatalf("messages = %+v", gotReq.Messages)
	}
	parts := gotReq.Messages[0].Content
	if len(parts) != 3 || parts[0].Type != "text" || parts[0].Text != prompt {
		t.Fatalf("parts = %+v", parts)
	}
	wantURLs := []string{
		"data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jpegBytes),
		"data:image/png;base64," + base64.StdEncoding.EncodeToString(png),
	}
	for i, want := range wantURLs {
		p := parts[i+1]
		if p.Type != "image_url" || p.ImageURL.URL != want {
			t.Errorf("parts[%d] = %+v, want image_url %q", i+1, p, want)
		}
	}
}

func TestOpenAIClient_NoAuthHeaderWithoutKey(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		fmt.Fprint(w, `{"choices":[{"message":{"content":"{}"}}]}`)
	}))
	defer srv.Close()

	content, err := vlm.NewOpenAI(srv.URL, "m", "").Complete(context.Background(), "p", [][]byte{{1}})
	if err != nil || content != "{}" {
		t.Fatalf("Complete = (%q, %v)", content, err)
	}
	if gotAuth != "" {
		t.Errorf("Authorization = %q, want empty", gotAuth)
	}
}

func TestOpenAIClient_EmptyImageListSendsTextOnly(t *testing.T) {
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotBody, _ = io.ReadAll(r.Body)
		fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"tags\":[]}"}}]}`)
	}))
	defer srv.Close()

	content, err := vlm.NewOpenAI(srv.URL, "m", "k").Complete(context.Background(), "p", nil)
	if err != nil || content != `{"tags":[]}` {
		t.Fatalf("Complete = (%q, %v)", content, err)
	}

	var got openAIChatRequest
	if err := json.Unmarshal(gotBody, &got); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	if len(got.Messages) != 1 || len(got.Messages[0].Content) != 1 || got.Messages[0].Content[0].Type != "text" {
		t.Fatalf("messages = %+v, want 1 text part", got.Messages)
	}
}

func TestOpenAIClient_JSONMode(t *testing.T) {
	cases := []struct {
		name       string
		opts       []vlm.Option
		images     [][]byte
		wantFormat string
	}{
		{"default is always", nil, [][]byte{jpegBytes}, "json_object"},
		{"always with image", []vlm.Option{vlm.WithJSONMode(vlm.JSONModeAlways)}, [][]byte{jpegBytes}, "json_object"},
		{"text-only omits format with image", []vlm.Option{vlm.WithJSONMode(vlm.JSONModeTextOnly)}, [][]byte{jpegBytes}, ""},
		{"text-only keeps format without image", []vlm.Option{vlm.WithJSONMode(vlm.JSONModeTextOnly)}, nil, "json_object"},
		{"off omits format", []vlm.Option{vlm.WithJSONMode(vlm.JSONModeOff)}, nil, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var gotBody []byte
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotBody, _ = io.ReadAll(r.Body)
				fmt.Fprint(w, `{"choices":[{"message":{"content":"{}"}}]}`)
			}))
			defer srv.Close()

			if _, err := vlm.NewOpenAI(srv.URL, "m", "k", c.opts...).Complete(context.Background(), "p", c.images); err != nil {
				t.Fatalf("Complete: %v", err)
			}
			var got openAIChatRequest
			if err := json.Unmarshal(gotBody, &got); err != nil {
				t.Fatalf("unmarshal body: %v", err)
			}
			var envelope map[string]json.RawMessage
			if err := json.Unmarshal(gotBody, &envelope); err != nil {
				t.Fatalf("unmarshal envelope: %v", err)
			}
			if c.wantFormat == "" {
				if raw, ok := envelope["response_format"]; ok {
					t.Errorf("response_format = %s, want absent", raw)
				}
				return
			}
			if got.ResponseFormat == nil || got.ResponseFormat.Type != c.wantFormat {
				t.Errorf("response_format = %+v, want %q", got.ResponseFormat, c.wantFormat)
			}
		})
	}
}
