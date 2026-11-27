package main

import (
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/cmd/webui/handlers"
	"github.com/gin-gonic/gin"
)

// GET / 渲染首页的回归门：首页路由由 HandleHome 改为 HandlePage("home","home") 后行为不变。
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
	if body := w.Body.String(); !strings.Contains(body, "首页") || !strings.Contains(body, "homePage()") {
		t.Error("GET / did not render the home page content")
	}
}
