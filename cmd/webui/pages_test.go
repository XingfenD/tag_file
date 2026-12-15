package main

import (
	"bytes"
	"html/template"
	"io/fs"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/cmd/webui/handlers"
	"golang.org/x/net/html"
)

// The page registry is the only place a page is declared: every template page
// is registered here, and every registry entry has a template file.
func TestPageRegistryCoversEveryPageTemplate(t *testing.T) {
	files, err := fs.ReadDir(templateFS, "templates")
	if err != nil {
		t.Fatalf("read templates: %v", err)
	}
	onDisk := map[string]bool{}
	for _, f := range files {
		name := f.Name()
		if f.IsDir() || !strings.HasSuffix(name, ".html") || name == "base.html" {
			continue
		}
		onDisk[strings.TrimSuffix(name, ".html")] = true
	}

	registered := map[string]bool{}
	for _, p := range handlers.Pages {
		registered[p.Name] = true
		if !onDisk[p.Name] {
			t.Errorf("page %q is registered without templates/%s.html", p.Name, p.Name)
		}
		if !strings.HasPrefix(p.Route, "/") {
			t.Errorf("page %q route = %q, want a leading slash", p.Name, p.Route)
		}
	}
	for name := range onDisk {
		if !registered[name] {
			t.Errorf("templates/%s.html is not in handlers.Pages", name)
		}
	}
}

// 模板层零后端数据：根 dot 传空 struct，任何 {{.Foo}} 类引用都会在模板求值
// 时直接报错；渲染结果同时必须可被 html.Parse 解析。
func TestPagesRenderWithZeroData(t *testing.T) {
	base, err := template.New("base").Funcs(handlers.FuncMap).ParseFS(templateFS, "templates/base.html")
	if err != nil {
		t.Fatalf("parse base: %v", err)
	}
	seen := map[string]bool{}
	for _, p := range handlers.Pages {
		if seen[p.Name] {
			continue
		}
		seen[p.Name] = true
		files := append([]string{"templates/" + p.Name + ".html"}, partialTemplates...)
		clone, cloneErr := base.Clone()
		if cloneErr != nil {
			t.Errorf("clone base for %s: %v", p.Name, cloneErr)
			continue
		}
		tmpl, tmplErr := clone.ParseFS(templateFS, files...)
		if tmplErr != nil {
			t.Errorf("parse %s: %v", p.Name, tmplErr)
			continue
		}
		var buf bytes.Buffer
		if execErr := tmpl.ExecuteTemplate(&buf, "base", struct{}{}); execErr != nil {
			t.Errorf("page %s references backend data or fails to render: %v", p.Name, execErr)
			continue
		}
		doc, parseErr := html.Parse(strings.NewReader(buf.String()))
		if parseErr != nil {
			t.Errorf("page %s rendered unparseable HTML: %v", p.Name, parseErr)
			continue
		}
		var pageStyles []string
		var walk func(*html.Node)
		walk = func(n *html.Node) {
			if n.Type == html.ElementNode && n.Data == "link" {
				rel, _ := nodeAttr(n, "rel")
				href, _ := nodeAttr(n, "href")
				if rel == "stylesheet" && strings.HasPrefix(href, "/static/css/") {
					if _, statErr := fs.Stat(staticFS, strings.TrimPrefix(href, "/")); statErr != nil {
						t.Errorf("page %s links missing stylesheet %s: %v", p.Name, href, statErr)
					}
					if strings.HasPrefix(href, "/static/css/pages/") {
						pageStyles = append(pageStyles, href)
					}
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
		}
		walk(doc)
		if p.Name == "home" && len(pageStyles) != 0 {
			t.Errorf("page home linked unexpected page stylesheets: %v", pageStyles)
		}
		if p.Name != "home" && len(pageStyles) != 1 {
			t.Errorf("page %s linked %d page stylesheets (%v), want 1", p.Name, len(pageStyles), pageStyles)
		}
	}
}
