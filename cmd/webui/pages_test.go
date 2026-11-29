package main

import (
	"bytes"
	"html/template"
	"io/fs"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/cmd/webui/handlers"
)

// renderBase renders the whole document (sidebar included) for one page.
func renderBase(t *testing.T) string {
	t.Helper()
	files := append([]string{"templates/base.html", "templates/home.html"}, partialTemplates...)
	tmpl, err := template.New("base").Funcs(handlers.FuncMap).ParseFS(templateFS, files...)
	if err != nil {
		t.Fatalf("parse base: %v", err)
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "base", map[string]any{"Active": "home", "Nav": handlers.Nav()}); err != nil {
		t.Fatalf("render base: %v", err)
	}
	return buf.String()
}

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

// The sidebar is rendered from the registry, not hand-written.
func TestNavRendersFromRegistry(t *testing.T) {
	out := renderBase(t)
	for _, p := range handlers.Nav() {
		if !strings.Contains(out, `href="`+p.Route+`"`) {
			t.Errorf("nav for %q missing from the rendered sidebar", p.Name)
		}
		if !strings.Contains(out, p.NavLabel) {
			t.Errorf("nav label %q missing from the rendered sidebar", p.NavLabel)
		}
	}
	for _, p := range handlers.Pages {
		if p.ShowInNav {
			continue
		}
		if strings.Contains(out, `title="`+p.NavLabel+`"`) && p.NavLabel != "" {
			t.Errorf("page %q is not a nav entry but renders one", p.Name)
		}
	}
}
