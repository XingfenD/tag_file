package vlm_test

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/XingfenD/tag_file/pkg/vlm"
)

var jpegBytes = []byte{0xFF, 0xD8, 0xFF, 0xE0}

func pngBytes(t *testing.T) []byte {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(
		"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==")
	if err != nil {
		t.Fatalf("decode test png: %v", err)
	}
	return data
}

type vlmContractTarget struct {
	name         string
	newClient    func(baseURL, model string) vlm.Client
	emptyAnswers []string
}

func contractTargets() []vlmContractTarget {
	return []vlmContractTarget{
		{
			name: "ollama",
			newClient: func(baseURL, model string) vlm.Client {
				return vlm.NewOllama(baseURL, model)
			},
			emptyAnswers: []string{
				`{"message":{"role":"assistant","content":""}}`,
			},
		},
		{
			name: "openai",
			newClient: func(baseURL, model string) vlm.Client {
				return vlm.NewOpenAI(baseURL, model, "k")
			},
			emptyAnswers: []string{
				`{"choices":[{"message":{"content":""}}]}`,
				`{"choices":[]}`,
			},
		},
		{
			name: "anthropic",
			newClient: func(baseURL, model string) vlm.Client {
				return vlm.NewAnthropic(baseURL, model, "k")
			},
			emptyAnswers: []string{
				`{"content":[]}`,
				`{"content":[{"type":"tool_use","text":"x"}]}`,
			},
		},
	}
}

func TestClientContract_HTTPErrorAndEmptyContent(t *testing.T) {
	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, "boom")
	}))
	defer failSrv.Close()

	longSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		fmt.Fprint(w, strings.Repeat("x", 250)+"TAIL")
	}))
	defer longSrv.Close()

	for _, target := range contractTargets() {
		t.Run(target.name, func(t *testing.T) {
			content, err := target.newClient(failSrv.URL, "m").Complete(context.Background(), "p", [][]byte{{1}})
			if err == nil {
				t.Fatalf("500 response returned %q, want error", content)
			}
			var statusErr *vlm.HTTPStatusError
			if !errors.As(err, &statusErr) {
				t.Fatalf("error %v (%T), want *vlm.HTTPStatusError", err, err)
			}
			if statusErr.StatusCode != http.StatusInternalServerError || !strings.Contains(string(statusErr.Body), "boom") {
				t.Errorf("HTTPStatusError = {Status:%d Body:%q}, want 500 and boom", statusErr.StatusCode, statusErr.Body)
			}
			if content != "" {
				t.Errorf("content = %q next to an error, want empty", content)
			}

			if _, err := target.newClient(longSrv.URL, "m").Complete(context.Background(), "p", nil); err == nil {
				t.Fatal("502 response returned nil error")
			} else {
				if !strings.Contains(err.Error(), strings.Repeat("x", 200)) {
					t.Errorf("error %q missing first 200 chars of body", err)
				}
				if strings.Contains(err.Error(), "TAIL") {
					t.Errorf("error %q was not truncated at 200 chars", err)
				}
			}

			for _, answer := range target.emptyAnswers {
				emptySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					fmt.Fprint(w, answer)
				}))
				content, err := target.newClient(emptySrv.URL, "m").Complete(context.Background(), "p", [][]byte{{1}})
				emptySrv.Close()
				if !errors.Is(err, vlm.ErrEmptyResponse) {
					t.Errorf("answer %s error = %v, want ErrEmptyResponse", answer, err)
				}
				if content != "" {
					t.Errorf("answer %s content = %q, want empty", answer, content)
				}
			}
		})
	}
}

func TestClientContract_MissingConfigAndTimeout(t *testing.T) {
	for _, target := range contractTargets() {
		t.Run(target.name, func(t *testing.T) {
			var hits atomic.Int32
			var releaseOnce sync.Once
			release := make(chan struct{})
			releaseHandler := func() { releaseOnce.Do(func() { close(release) }) }

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				select {
				case <-release:
				case <-r.Context().Done():
				case <-time.After(5 * time.Second):
				}
			}))
			defer srv.Close()
			defer releaseHandler()

			if _, err := target.newClient(srv.URL, "").Complete(context.Background(), "p", [][]byte{{1}}); !errors.Is(err, vlm.ErrMissingModel) {
				t.Errorf("empty model error = %v, want ErrMissingModel", err)
			}
			if _, err := target.newClient("", "m").Complete(context.Background(), "p", [][]byte{{1}}); !errors.Is(err, vlm.ErrMissingBaseURL) {
				t.Errorf("empty base URL error = %v, want ErrMissingBaseURL", err)
			}
			if got := hits.Load(); got != 0 {
				t.Errorf("server contacted %d times by unconfigured client, want 0", got)
			}

			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
			defer cancel()

			_, err := target.newClient(srv.URL, "m").Complete(ctx, "p", [][]byte{{1}})
			releaseHandler()
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("timeout error = %v, want context.DeadlineExceeded", err)
			}
		})
	}
}

func TestClientContract_UndecodableSuccessBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "not json at all")
	}))
	defer srv.Close()

	for _, target := range contractTargets() {
		t.Run(target.name, func(t *testing.T) {
			content, err := target.newClient(srv.URL, "m").Complete(context.Background(), "p", [][]byte{{1}})
			if err == nil {
				t.Fatalf("non-JSON 200 returned %q, want error", content)
			}
			var decodeErr *vlm.DecodeError
			if !errors.As(err, &decodeErr) {
				t.Fatalf("error %v (%T), want *vlm.DecodeError", err, err)
			}
			if errors.Is(err, vlm.ErrEmptyResponse) {
				t.Errorf("non-JSON 200 reported ErrEmptyResponse")
			}
			if content != "" {
				t.Errorf("content = %q next to an error, want empty", content)
			}
			if !strings.Contains(err.Error(), "not json at all") {
				t.Errorf("error %q missing offending response body", err)
			}
		})
	}
}
