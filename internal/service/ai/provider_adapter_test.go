package ai

// The wire protocol, auth, timeout and JSON-mode behaviour now lives in
// pkg/vlm. What these tests pin is the service layer's adapter: the Chinese
// wording the task log and review queue show, and the refine-switch mapping
// onto the transport's JSON policy.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/XingfenD/tag_file/pkg/vlm"
)

func TestProviderClients_MissingConfigWording(t *testing.T) {
	cases := []struct {
		label string
		new   func(baseURL, model string) VisionClient
	}{
		{"Ollama", func(u, m string) VisionClient {
			return buildClient(EndpointConfig{Provider: ProviderOllama, URL: u, Model: m}, vlm.JSONModeAlways)
		}},
		{"OpenAI", func(u, m string) VisionClient {
			return buildClient(EndpointConfig{Provider: ProviderOpenAI, URL: u, Model: m, APIKey: "k"}, vlm.JSONModeAlways)
		}},
		{"Anthropic", func(u, m string) VisionClient {
			return buildClient(EndpointConfig{Provider: ProviderAnthropic, URL: u, Model: m, APIKey: "k"}, vlm.JSONModeAlways)
		}},
	}

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
	}))
	defer srv.Close()

	for _, c := range cases {
		t.Run(c.label, func(t *testing.T) {
			_, err := c.new(srv.URL, "").Recognize(context.Background(), "p", [][]byte{{1}})
			if want := "未配置 " + c.label + " 模型名"; err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("empty model error = %v, want it to contain %q", err, want)
			}

			_, err = c.new("", "m").Recognize(context.Background(), "p", [][]byte{{1}})
			if want := "未配置 " + c.label + " 服务地址"; err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("empty URL error = %v, want it to contain %q", err, want)
			}
		})
	}
	if got := hits.Load(); got != 0 {
		t.Errorf("unconfigured clients contacted the server %d times, want 0", got)
	}
}

// TestProviderClient_ErrorsStayMatchable pins that re-wording a failure does
// not cut callers off from the technical cause: every adapted sentinel and
// typed error must still answer errors.Is / errors.As.
func TestProviderClient_ErrorsStayMatchable(t *testing.T) {
	client := buildClient(EndpointConfig{Provider: ProviderOllama, URL: "http://example.invalid", Model: ""}, vlm.JSONModeAlways)

	if _, err := client.Recognize(context.Background(), "p", nil); !errors.Is(err, vlm.ErrMissingModel) {
		t.Errorf("missing model error = %v, want errors.Is(err, vlm.ErrMissingModel)", err)
	}

	client = buildClient(EndpointConfig{Provider: ProviderOllama, URL: "", Model: "m"}, vlm.JSONModeAlways)
	if _, err := client.Recognize(context.Background(), "p", nil); !errors.Is(err, vlm.ErrMissingBaseURL) {
		t.Errorf("missing base URL error = %v, want errors.Is(err, vlm.ErrMissingBaseURL)", err)
	}

	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		fmt.Fprint(w, "upstream down")
	}))
	defer failSrv.Close()

	_, err := buildClient(EndpointConfig{Provider: ProviderOpenAI, URL: failSrv.URL, Model: "m", APIKey: "k"}, vlm.JSONModeAlways).Recognize(context.Background(), "p", nil)
	var statusErr *vlm.HTTPStatusError
	if !errors.As(err, &statusErr) || statusErr.StatusCode != http.StatusBadGateway {
		t.Errorf("status error = %v, want errors.As to reach *vlm.HTTPStatusError with status %d", err, http.StatusBadGateway)
	}

	emptySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"choices":[]}`)
	}))
	defer emptySrv.Close()

	_, err = buildClient(EndpointConfig{Provider: ProviderOpenAI, URL: emptySrv.URL, Model: "m", APIKey: "k"}, vlm.JSONModeAlways).Recognize(context.Background(), "p", nil)
	if !errors.Is(err, vlm.ErrEmptyResponse) {
		t.Errorf("empty answer error = %v, want errors.Is(err, vlm.ErrEmptyResponse)", err)
	}

	htmlSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "not json at all")
	}))
	defer htmlSrv.Close()

	_, err = buildClient(EndpointConfig{Provider: ProviderOpenAI, URL: htmlSrv.URL, Model: "m", APIKey: "k"}, vlm.JSONModeAlways).Recognize(context.Background(), "p", nil)
	var decodeErr *vlm.DecodeError
	if !errors.As(err, &decodeErr) {
		t.Errorf("decode error = %v, want errors.As to reach *vlm.DecodeError", err)
	}

	closedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	closedURL := closedSrv.URL
	closedSrv.Close()

	_, err = buildClient(EndpointConfig{Provider: ProviderOllama, URL: closedURL, Model: "m"}, vlm.JSONModeAlways).Recognize(context.Background(), "p", nil)
	var opErr *vlm.OpError
	if !errors.As(err, &opErr) || opErr.Op != vlm.OpSend {
		t.Errorf("transport error = %v, want errors.As to reach *vlm.OpError with op %q", err, vlm.OpSend)
	}
}

func TestProviderClient_WordsHTTPAndParseFailures(t *testing.T) {
	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, "boom")
	}))
	defer failSrv.Close()

	client := buildClient(EndpointConfig{Provider: ProviderOpenAI, URL: failSrv.URL, Model: "m", APIKey: "k"}, vlm.JSONModeAlways)
	content, err := client.Recognize(context.Background(), "p", [][]byte{{1}})
	if err == nil {
		t.Fatalf("Recognize on a 500 answered %q, want an error", content)
	}
	for _, want := range []string{"OpenAI 返回状态码 500", "boom"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q, want it to contain %q", err, want)
		}
	}

	htmlSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "not json at all")
	}))
	defer htmlSrv.Close()

	_, err = buildClient(EndpointConfig{Provider: ProviderOpenAI, URL: htmlSrv.URL, Model: "m", APIKey: "k"}, vlm.JSONModeAlways).Recognize(context.Background(), "p", [][]byte{{1}})
	if err == nil {
		t.Fatal("Recognize on a non-JSON 200 returned no error")
	}
	if !strings.Contains(err.Error(), "解析 OpenAI 响应失败") || !strings.Contains(err.Error(), "not json at all") {
		t.Errorf("error %q, want 解析 OpenAI 响应失败 and the offending body", err)
	}

	emptySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"choices":[]}`)
	}))
	defer emptySrv.Close()

	_, err = buildClient(EndpointConfig{Provider: ProviderOpenAI, URL: emptySrv.URL, Model: "m", APIKey: "k"}, vlm.JSONModeAlways).Recognize(context.Background(), "p", nil)
	if err == nil || !strings.Contains(err.Error(), "模型返回空内容") {
		t.Errorf("empty answer error = %v, want 模型返回空内容", err)
	}
}

func TestProviderClient_DeadlineStaysAttributable(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer srv.Close()
	defer close(release)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	_, err := buildClient(EndpointConfig{Provider: ProviderAnthropic, URL: srv.URL, Model: "m", APIKey: "k"}, vlm.JSONModeAlways).Recognize(ctx, "p", [][]byte{{1}})
	if err == nil {
		t.Fatal("Recognize against a silent server returned no error")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error %v does not report the deadline that was exceeded", err)
	}
}

// TestOpenAIClient_JSONModeReachesTransport pins the policy plumbing: text-only
// omits response_format on image-bearing calls while keeping it for text, and
// always asks for it on every call.
func TestOpenAIClient_JSONModeReachesTransport(t *testing.T) {
	cases := []struct {
		name       string
		jsonMode   vlm.JSONMode
		images     [][]byte
		wantFormat bool
	}{
		{"always keeps response_format with images", vlm.JSONModeAlways, [][]byte{{1}}, true},
		{"text-only omits response_format with images", vlm.JSONModeTextOnly, [][]byte{{1}}, false},
		{"text-only keeps response_format for text", vlm.JSONModeTextOnly, nil, true},
		{"off omits response_format", vlm.JSONModeOff, nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var gotBody []byte
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotBody, _ = io.ReadAll(r.Body)
				fmt.Fprint(w, `{"choices":[{"message":{"content":"{}"}}]}`)
			}))
			defer srv.Close()

			client := buildClient(EndpointConfig{Provider: ProviderOpenAI, URL: srv.URL, Model: "m", APIKey: "k"}, c.jsonMode)
			if _, err := client.Recognize(context.Background(), "p", c.images); err != nil {
				t.Fatalf("Recognize: %v", err)
			}
			hasFormat := strings.Contains(string(gotBody), "response_format")
			if hasFormat != c.wantFormat {
				t.Errorf("body %s has response_format=%v, want %v", gotBody, hasFormat, c.wantFormat)
			}
		})
	}
}
