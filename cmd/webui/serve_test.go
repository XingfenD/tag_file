package main

import (
	"context"
	"errors"
	"html/template"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/XingfenD/tag_file/cmd/webui/handlers"
	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
)

// Shutdown runs in order: stop accepting requests, then let the worker wind
// down. The worker hook checks the listener is already closed, which is the
// part a caller cannot see from the outside.
func TestServeShutsDownThenStopsWorker(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()

	var order []string
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			order = append(order, "request")
			w.WriteHeader(http.StatusOK)
		}), func() {
			order = append(order, "worker")
			if conn, dialErr := net.DialTimeout("tcp", addr, 200*time.Millisecond); dialErr == nil {
				conn.Close()
				order = append(order, "listener still open")
			}
		})
	}()

	resp, err := http.Get("http://" + addr + "/")
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	resp.Body.Close()

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve returned %v, want nil after a graceful shutdown", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serve did not return after the context was cancelled")
	}

	want := []string{"request", "worker"}
	if len(order) != len(want) || order[0] != want[0] || order[1] != want[1] {
		t.Errorf("order = %v, want %v (listener closed before the worker stops)", order, want)
	}
}

// A listener failure is reported and still stops the worker.
func TestServeReportsListenFailureAndStopsWorker(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	ln.Close()

	stopped := false
	err = serve(context.Background(), ln, http.NotFoundHandler(), func() { stopped = true })
	if err == nil || errors.Is(err, http.ErrServerClosed) {
		t.Fatalf("serve = %v, want the listener error", err)
	}
	if !stopped {
		t.Error("worker was not stopped after the listener failed")
	}
}

// A long-lived SSE handler blocks Shutdown until its request context ends.
// Binding the server's BaseContext to ctx makes cancellation unblock it at once.
func TestServe_CancelsActiveSSEOnShutdown(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			close(started)
			<-r.Context().Done()
		}), func() {})
	}()

	go func() {
		resp, getErr := http.Get("http://" + addr + "/events")
		if getErr == nil {
			resp.Body.Close()
		}
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("handler never started")
	}
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve = %v, want nil", err)
		}
	case <-time.After(time.Second):
		t.Fatal("serve did not return within 1s; an active SSE request kept Shutdown waiting")
	}
}

// GET / 渲染首页, 页面根上挂着 homePage 组件。
func TestHomeRouteRenders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	base, err := template.New("base").Funcs(handlers.FuncMap).ParseFS(templateFS, "templates/base.html")
	if err != nil {
		t.Fatal(err)
	}
	files := append([]string{"templates/home.html"}, partialTemplates...)
	home, err := template.Must(base.Clone()).ParseFS(templateFS, files...)
	if err != nil {
		t.Fatal(err)
	}
	s := handlers.NewServer(map[string]*template.Template{"home": home})
	r := gin.New()
	s.RegisterRoutes(r)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", w.Code)
	}

	doc, err := html.Parse(strings.NewReader(w.Body.String()))
	if err != nil {
		t.Fatalf("parse GET / body: %v", err)
	}
	if !hasComponent(doc, "homePage(") {
		t.Error("GET / did not wire the home page root (no x-data with homePage)")
	}
}

// hasComponent reports whether any element's x-data mounts the named component.
func hasComponent(doc *html.Node, component string) bool {
	if doc.Type == html.ElementNode {
		for _, attr := range doc.Attr {
			if attr.Key == "x-data" && strings.Contains(attr.Val, component) {
				return true
			}
		}
	}
	for child := doc.FirstChild; child != nil; child = child.NextSibling {
		if hasComponent(child, component) {
			return true
		}
	}
	return false
}

// 推荐模式不再由后端注入：GET /files/recommend 渲染出的工作台根组件必须是无参
// fileDetailPage()，模式判定完全在前端按路径进行。
func TestRecommendRouteRendersArglessDetailComponent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	base, err := template.New("base").Funcs(handlers.FuncMap).ParseFS(templateFS, "templates/base.html")
	if err != nil {
		t.Fatal(err)
	}
	clone, err := base.Clone()
	if err != nil {
		t.Fatal(err)
	}
	files := append([]string{"templates/file_detail.html"}, partialTemplates...)
	tmpl, err := clone.ParseFS(templateFS, files...)
	if err != nil {
		t.Fatal(err)
	}
	s := handlers.NewServer(map[string]*template.Template{"file_detail": tmpl})
	r := gin.New()
	s.RegisterRoutes(r)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/files/recommend", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("GET /files/recommend status = %d, want 200", w.Code)
	}
	doc, err := html.Parse(strings.NewReader(w.Body.String()))
	if err != nil {
		t.Fatalf("parse body: %v", err)
	}
	var expr string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if expr == "" {
			if n.Type == html.ElementNode {
				for _, a := range n.Attr {
					if a.Key == "x-data" && strings.HasPrefix(a.Val, "fileDetailPage(") {
						expr = a.Val
					}
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
		}
	}
	walk(doc)
	if expr != "fileDetailPage()" {
		t.Errorf("recommend 页 x-data = %q, want \"fileDetailPage()\"", expr)
	}
}
