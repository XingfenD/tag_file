package vlm

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// 每次调用只应有一个 deadline 来源：请求 context。http.Client.Timeout 与它同时
// 生效时，先到的一方会把错误变成 Client.Timeout，调用方就无法用 errors.Is 判断
// 是超时还是取消。
func TestNewClientConfig_LeavesTheDeadlineToTheRequest(t *testing.T) {
	cfg := newClientConfig(nil)
	if cfg.httpClient.Timeout != 0 {
		t.Fatalf("http.Client.Timeout = %v, want 0 (context owns the deadline)", cfg.httpClient.Timeout)
	}
}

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
