package main

import (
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

	seen := map[string]bool{}
	for _, p := range handlers.Pages {
		if seen[p.Name] {
			continue
		}
		seen[p.Name] = true

		want := renderPageContent(t, p.Name)
		path := filepath.Join(jsFixtureDir, p.Name+".html")
		if write {
			if err := os.WriteFile(path, []byte(want), 0o644); err != nil {
				t.Fatalf("write %s: %v", path, err)
			}
			continue
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s: %v — regenerate with %s", p.Name, err, regen)
		}
		if string(got) != want {
			t.Errorf("%s: fixture is stale — regenerate with %s", p.Name, regen)
		}
	}
}
