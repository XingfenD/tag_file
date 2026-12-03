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

type chatRequest struct {
	Model    string `json:"model"`
	Stream   *bool  `json:"stream"`
	Format   string `json:"format"`
	Messages []struct {
		Role    string   `json:"role"`
		Content string   `json:"content"`
		Images  []string `json:"images"`
	} `json:"messages"`
}

func TestOllamaClient_SendsPromptAndBase64Images(t *testing.T) {
	var gotMethod, gotPath, gotContentType string
	var gotReq chatRequest

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotContentType = r.Header.Get("Content-Type")
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		if err := json.Unmarshal(body, &gotReq); err != nil {
			t.Errorf("request body is not valid JSON (%s): %v", body, err)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"model":"llava:13b","message":{"role":"assistant","content":"{\"tags\":[]}"}}`)
	}))
	defer srv.Close()

	client := vlm.NewOllama(srv.URL+"/", "llava:13b")
	prompt := `请为这张图挑标签,分类名固定为 "动物"`
	content, err := client.Complete(context.Background(), prompt, [][]byte{{1, 2, 3}, {4, 5, 6}})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if content != `{"tags":[]}` {
		t.Errorf("Complete = %q, want verbatim JSON", content)
	}
	if gotMethod != http.MethodPost || gotPath != "/api/chat" || gotContentType != "application/json" {
		t.Errorf("request = %s %s ct=%q", gotMethod, gotPath, gotContentType)
	}
	if gotReq.Model != "llava:13b" || gotReq.Stream == nil || *gotReq.Stream || gotReq.Format != "json" {
		t.Errorf("req = %+v, want model=llava:13b stream=false format=json", gotReq)
	}
	if len(gotReq.Messages) != 1 || gotReq.Messages[0].Role != "user" || gotReq.Messages[0].Content != prompt {
		t.Fatalf("messages = %+v", gotReq.Messages)
	}
	wantImages := []string{
		base64.StdEncoding.EncodeToString([]byte{1, 2, 3}),
		base64.StdEncoding.EncodeToString([]byte{4, 5, 6}),
	}
	if len(gotReq.Messages[0].Images) != len(wantImages) {
		t.Fatalf("images = %v, want %v", gotReq.Messages[0].Images, wantImages)
	}
	for i, want := range wantImages {
		if gotReq.Messages[0].Images[i] != want {
			t.Errorf("images[%d] = %q, want %q", i, gotReq.Messages[0].Images[i], want)
		}
	}
}

func TestOllamaClient_EmptyImageListSendsAnArray(t *testing.T) {
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotBody, _ = io.ReadAll(r.Body)
		fmt.Fprint(w, `{"message":{"role":"assistant","content":"{\"tags\":[]}"}}`)
	}))
	defer srv.Close()

	content, err := vlm.NewOllama(srv.URL, "llava:13b").Complete(context.Background(), "p", nil)
	if err != nil || content != `{"tags":[]}` {
		t.Fatalf("Complete = (%q, %v)", content, err)
	}

	var got chatRequest
	if err := json.Unmarshal(gotBody, &got); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	if len(got.Messages) != 1 || got.Messages[0].Images == nil || len(got.Messages[0].Images) != 0 {
		t.Fatalf("messages[0].images = %#v, want empty non-nil slice", got.Messages)
	}
}

func TestOllamaClient_JSONMode(t *testing.T) {
	cases := []struct {
		name   string
		mode   vlm.JSONMode
		images [][]byte
		want   string
	}{
		{"off", vlm.JSONModeOff, [][]byte{{1}}, ""},
		{"always with image", vlm.JSONModeAlways, [][]byte{{1}}, "json"},
		{"text-only with image", vlm.JSONModeTextOnly, [][]byte{{1}}, ""},
		{"text-only without image", vlm.JSONModeTextOnly, nil, "json"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got chatRequest
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				if err := json.Unmarshal(body, &got); err != nil {
					t.Errorf("unmarshal body: %v", err)
				}
				fmt.Fprint(w, `{"message":{"content":"{}"}}`)
			}))
			defer srv.Close()

			if _, err := vlm.NewOllama(srv.URL, "m", vlm.WithJSONMode(c.mode)).Complete(context.Background(), "p", c.images); err != nil {
				t.Fatalf("Complete: %v", err)
			}
			if got.Format != c.want {
				t.Errorf("format = %q, want %q", got.Format, c.want)
			}
		})
	}
}
