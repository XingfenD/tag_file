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
		var walk func(*html.Node)
		walk = func(n *html.Node) {
			if n.Type == html.ElementNode {
				for _, a := range n.Attr {
					if a.Key != "href" && a.Key != "src" {
						continue
					}
					if !strings.HasPrefix(a.Val, "/static/") {
						continue
					}
					if _, statErr := fs.Stat(staticFS, strings.TrimPrefix(a.Val, "/")); statErr != nil {
						t.Errorf("page %s references missing static asset %s: %v", p.Name, a.Val, statErr)
					}
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
		}
		walk(doc)
	}
}
