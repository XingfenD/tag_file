package vlm

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// Snippet is what every provider error quotes from a failed response, so its
// two properties are pinned here: rune-safe truncation and trimming.
func TestSnippet(t *testing.T) {
	got := Snippet([]byte(strings.Repeat("模", bodySnippetRunes+50)))
	runes := []rune(got)
	if len(runes) != bodySnippetRunes+1 {
		t.Fatalf("Snippet = %d runes, want %d (200 + 省略号)", len(runes), bodySnippetRunes+1)
	}
	if !utf8.ValidString(got) {
		t.Fatal("Snippet 不是合法 UTF-8: 切在了字节中间")
	}
	if !strings.HasSuffix(got, "…") {
		t.Errorf("Snippet 应以 … 结尾, got %q", got)
	}

	if got := Snippet([]byte("  hi  ")); got != "hi" {
		t.Errorf("Snippet 短 body = %q, want trimmed %q", got, "hi")
	}
}

// 每次调用只应有一个 deadline 来源：请求 context。http.Client.Timeout 与它同时
// 生效时，先到的一方会把错误变成 Client.Timeout，调用方就无法用 errors.Is 判断
// 是超时还是取消。
func TestCompleteJSON_DeadlineComesFromContext(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
	}))
	defer srv.Close()

	cfg := newClientConfig([]Option{func(c *clientConfig) {
		c.timeout = 20 * time.Millisecond
	}})
	var reply map[string]any
	err := completeJSON(context.Background(), cfg, srv.URL, "m", "/v1/chat", map[string]any{"a": 1}, &reply, nil, "test")
	if err == nil {
		t.Fatal("completeJSON 应超时返回错误")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
}
