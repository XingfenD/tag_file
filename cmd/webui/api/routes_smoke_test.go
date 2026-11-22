package api

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
)

// 覆盖 RegisterRoutes 里除 scan / import / raw / export 之外的全部 33 条路由。
// 钉的是路由注册与取参链路：404 说明路由没注册上，500 说明 panic 被 Recovery 吞了。
func TestAllRoutes_RespondWithEnvelope(t *testing.T) {
	r := newTestEngine(t)
	f := seedFixture(t, "a.txt")

	var cat model.TagCategory
	if err := testDB.First(&cat).Error; err != nil {
		t.Fatal(err)
	}
	var assoc model.TagGroupTag
	if err := testDB.Where("group_id = ?", f.DefaultGroup).First(&assoc).Error; err != nil {
		t.Fatal(err)
	}

	searchQuery := `{"logic":"and","conditions":[{"type":"filename","op":"contains","value":"a"}]}`

	// 删标签/分类的两条排在最后：它们会拆掉 fixture，让后续路由测不到业务逻辑。
	// wantOK 只给三条 DELETE 二次确认位：它们必须真的删成功，400 不算过。
	routes := []struct {
		method, target, body string
		wantOK               bool
	}{
		{"GET", "/api/categories", "", false},
		{"POST", "/api/categories", "name=smoke-cat&description=d", false},
		{"PUT", fmt.Sprintf("/api/categories/%d", cat.CategoryID), "name=类型&description=d", false},
		{"GET", fmt.Sprintf("/api/tags?category_id=%d", cat.CategoryID), "", false},
		{"POST", "/api/tags", fmt.Sprintf("category_id=%d&tag_name=smoke-tag", cat.CategoryID), false},
		{"PUT", fmt.Sprintf("/api/tags/%d", f.TagID), "tag_name=tmp&description=d", false},
		{"GET", "/api/tags/values?tag_name=tmp", "", false},
		{"GET", "/api/tags/values/batch?names=tmp", "", false},
		{"POST", "/api/tags/values", "tag_name=tmp&value=v2", false},
		{"GET", "/api/files", "", false},
		{"GET", "/api/files/dirs", "", false},
		{"GET", "/api/files/expand?dir=.", "", false},
		{"GET", "/api/files/random", "", false},
		{"GET", "/api/files/detail/" + f.Path, "", false},
		{"GET", "/api/files/groups/" + f.Path, "", false},
		{"POST", "/api/files/done", "file_path=" + f.Path + "&done=true", false},
		{"POST", "/api/files/tag", fmt.Sprintf("file_path=%s&tag_id=%d", f.Path, f.TagID), false},
		{"PUT", "/api/files/tag", fmt.Sprintf("id=%d&value=v1", assoc.ID), false},
		{"POST", "/api/files/group", "file_path=" + f.Path + "&group_name=smoke-group", false},
		{"PUT", fmt.Sprintf("/api/files/group/%d", f.ExtraGroup), "file_path=" + f.Path + "&group_name=renamed", false},
		{"PUT", "/api/files/rename", "file_path=" + f.Path + "&new_name=b.txt", false},
		{"GET", "/api/schemas", "", false},
		{"POST", "/api/schemas", "name=smoke-schema", false},
		{"GET", "/api/schemas/panels?file_path=" + f.Path, "", false},
		{"POST", "/api/schemas/apply", "file_path=" + f.Path + "&field_id=1&value=x", false},
		{"GET", "/api/config", "", false},
		{"GET", "/api/config/schema", "", false},
		{"POST", "/api/config/group", "group=ai", false},
		{"POST", "/api/config", "key=smoke&value=1", false},
		{"PUT", "/api/config/smoke", "value=2", false},
		{"DELETE", "/api/config/smoke", "", false},
		{"POST", "/api/search", "query=" + url.QueryEscape(searchQuery), false},
		{"DELETE", fmt.Sprintf("/api/files/tag?file_path=%s&tag_id=%d&tag_value=v1", f.Path, f.TagID), "", true},
		{"DELETE", fmt.Sprintf("/api/files/group/%d?file_path=%s", f.ExtraGroup, f.Path), "", true},
		{"DELETE", "/api/tags/values?tag_name=tmp&value=v1", "", true},
		{"DELETE", fmt.Sprintf("/api/tags/%d", f.TagID), "", false},
		{"DELETE", fmt.Sprintf("/api/categories/%d", cat.CategoryID), "", false},
	}

	for _, rt := range routes {
		t.Run(rt.method+" "+rt.target, func(t *testing.T) {
			code, out := doRequest(t, r, rt.method, rt.target, rt.body)
			// Envelope shape is the contract here; the status class is asserted
			// per endpoint in the dedicated tests.
			if code != 200 && code != 400 && code != 404 && code != 409 {
				t.Fatalf("got %d %v, want a 2xx/4xx envelope", code, out)
			}
			if _, ok := out["ok"]; !ok {
				t.Fatalf("response has no ok key: %v", out)
			}
			if rt.wantOK && out["ok"] != true {
				t.Fatalf("got %d %v, want ok=true", code, out)
			}
		})
	}
}

func TestExport_ReturnsSQL(t *testing.T) {
	r := newTestEngine(t)
	seedFixture(t, "a.txt")

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/api/export", nil))
	if w.Code != 200 {
		t.Fatalf("got %d, want 200 (body=%s)", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/sql" {
		t.Fatalf("Content-Type = %q, want application/sql", ct)
	}
	if !strings.Contains(w.Body.String(), "CREATE TABLE") {
		t.Fatalf("dump has no CREATE TABLE: %s", w.Body.String())
	}
}

func TestFileRaw_ReturnsBytes(t *testing.T) {
	r := newTestEngine(t)
	path := filepath.Join(t.TempDir(), "raw.txt")
	if err := os.WriteFile(path, []byte("raw-content"), 0644); err != nil {
		t.Fatal(err)
	}
	f := seedFixture(t, path)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", fmt.Sprintf("/api/files/raw/%d", f.FileID), nil))
	if w.Code != 200 {
		t.Fatalf("got %d, want 200 (body=%s)", w.Code, w.Body.String())
	}
	if w.Body.String() != "raw-content" {
		t.Fatalf("body = %q, want raw-content", w.Body.String())
	}
}

// scan 落 .tagfile/scan_state、import 往 cwd 复制文件，两者都必须隔离到临时 cwd。
func TestFilesystemRoutes(t *testing.T) {
	ws := t.TempDir()
	t.Chdir(ws)
	// 索引以工作目录为基准，被扫描的目录必须落在工作目录之内。
	src := filepath.Join(ws, "incoming")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "x.txt"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	r := newTestEngine(t)

	code, out := doRequest(t, r, "POST", "/api/files/scan", "dir="+url.QueryEscape(src))
	if code != 200 || out["ok"] != true {
		t.Fatalf("scan: got %d %v, want 200 ok=true", code, out)
	}

	// 导入相反：工作目录之外的文件要能被复制进来。
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "y.txt"), []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out = doRequest(t, r, "POST", "/api/files/import", "path="+url.QueryEscape(filepath.Join(outside, "y.txt")))
	if code != 200 || out["ok"] != true {
		t.Fatalf("import: got %d %v, want 200 ok=true", code, out)
	}
}
