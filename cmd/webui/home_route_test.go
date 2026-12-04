package main

import (
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/cmd/webui/handlers"
	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
)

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
