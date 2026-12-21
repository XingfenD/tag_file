package main

import (
	"bytes"
	"html/template"
	"os"
	"path/filepath"
	"testing"

	"github.com/XingfenD/tag_file/cmd/webui/handlers"
)

const jsFixtureDir = "../../tests/fixtures"

// tests/js 的组件测试挂载真实渲染结果：fixture 就是各页面 content 块的渲染输出，
// 模板改动后用 TAGFILE_WRITE_FIXTURES=1 重写，否则本测试报过期。
func TestJSFixturesMatchTemplates(t *testing.T) {
	write := os.Getenv("TAGFILE_WRITE_FIXTURES") == "1"
	if write {
		if err := os.MkdirAll(jsFixtureDir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", jsFixtureDir, err)
		}
	}
	const regen = "TAGFILE_WRITE_FIXTURES=1 go test ./cmd/webui -run TestJSFixturesMatchTemplates"

	check := func(name, want string) {
		t.Helper()
		path := filepath.Join(jsFixtureDir, name+".html")
		if write {
			if err := os.WriteFile(path, []byte(want), 0o644); err != nil {
				t.Fatalf("write %s: %v", path, err)
			}
			return
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s: %v — regenerate with %s", name, err, regen)
		}
		if string(got) != want {
			t.Errorf("%s: fixture is stale — regenerate with %s", name, regen)
		}
	}

	seen := map[string]bool{}
	for _, p := range handlers.Pages {
		if seen[p.Name] {
			continue
		}
		seen[p.Name] = true
		check(p.Name, renderPageContent(t, p.Name))
	}
	check("autocomplete", renderAutocompleteFixture(t))
}

// autocompleteField 是组件 partial，单独渲染供 JS 组件测试挂载真实模板输出。
func renderAutocompleteFixture(t *testing.T) string {
	t.Helper()
	tmpl, err := template.New("ac").Funcs(handlers.FuncMap).ParseFS(templateFS,
		"templates/partials/autocomplete.html", "templates/partials/skeleton.html")
	if err != nil {
		t.Fatalf("parse autocomplete partials: %v", err)
	}
	var buf bytes.Buffer
	if _, err := tmpl.New("autocompleteFixture").Parse(`{{define "autocompleteFixture"}}<div x-data="__autocompleteOuter()">{{template "autocompleteField" .}}</div>{{end}}`); err != nil {
		t.Fatalf("parse autocomplete fixture wrapper: %v", err)
	}
	if err := tmpl.ExecuteTemplate(&buf, "autocompleteFixture", map[string]any{"PickMethod": "pick"}); err != nil {
		t.Fatalf("render autocompleteFixture: %v", err)
	}
	return buf.String()
}
