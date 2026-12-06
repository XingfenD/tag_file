package main

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/cmd/webui/handlers"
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
