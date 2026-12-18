package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/testdb"
	"github.com/XingfenD/tag_file/pkg/configschema"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// newTestEngine 每次建一座 fresh 库并装配全新服务图；测试之间不共享状态。
func newTestEngine(t *testing.T) (*gin.Engine, *gorm.DB) {
	t.Helper()
	db := testdb.New(t)
	return newEngine(app.New(db)), db
}

// newTestEngineWithBlocks adds fixture blocks to the app's registry before
// routing, so schema tests can exercise extra descriptors.
func newTestEngineWithBlocks(t *testing.T, blocks ...configschema.ConfigBlockDescriptor) (*gin.Engine, *gorm.DB) {
	t.Helper()
	db := testdb.New(t)
	return newEngine(app.New(db, app.WithSchemaBlocks(blocks...))), db
}

func newEngine(a *app.App) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	NewRouter(a.Category, a.Tag, a.File, a.Search, a.Config, a.Export, a.AI, "", "").RegisterRoutes(r.Group("/api"))
	return r
}

func doRequest(t *testing.T, r *gin.Engine, method, target, body string) (int, map[string]any) {
	t.Helper()
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, target, nil)
	} else {
		req = httptest.NewRequest(method, target, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return serveRequest(t, r, req)
}

func doJSONRequest(t *testing.T, r *gin.Engine, method, target, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	return serveRequest(t, r, req)
}

func serveRequest(t *testing.T, r *gin.Engine, req *http.Request) (int, map[string]any) {
	t.Helper()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s %s: %v (body=%s)", req.Method, req.URL.Path, err, w.Body.String())
	}
	return w.Code, out
}

type fixture struct {
	Path         string
	FileID       uint
	TagID        uint
	DefaultGroup uint
	ExtraGroup   uint
}

// 直接写库造数据，避免走 scan 触发 .tagfile/scan_state 落盘与 cwd 依赖。
func seedFixture(t *testing.T, db *gorm.DB, path string) fixture {
	t.Helper()
	cat := model.TagCategory{CategoryName: "类型"}
	mustCreate(t, db, &cat)
	tag := model.Tag{CategoryID: cat.CategoryID, TagName: "tmp"}
	mustCreate(t, db, &tag)
	mustCreate(t, db, &model.TagValue{TagID: tag.TagID, Value: "v1"})
	f := model.File{FilePath: path, FileName: filepath.Base(path), FileSize: 12, FileType: "text/plain", TagCnt: 1}
	mustCreate(t, db, &f)
	dg := model.TagGroup{FileID: f.FileID, GroupName: "default", IsDefault: true}
	eg := model.TagGroup{FileID: f.FileID, GroupName: "extra", IsDefault: false}
	mustCreate(t, db, &dg)
	mustCreate(t, db, &eg)
	mustCreate(t, db, &model.TagGroupTag{GroupID: dg.GroupID, FileID: f.FileID, TagID: tag.TagID, TagValue: ""})
	return fixture{Path: path, FileID: f.FileID, TagID: tag.TagID, DefaultGroup: dg.GroupID, ExtraGroup: eg.GroupID}
}

func mustCreate(t *testing.T, db *gorm.DB, v any) {
	t.Helper()
	if err := db.Create(v).Error; err != nil {
		t.Fatal(err)
	}
}

func TestComputePaginationEmptyTotal(t *testing.T) {
	for _, page := range []int{1, 5} {
		pg := computePagination(0, page, 20)
		if pg.Page != 1 || pg.TotalPages != 0 || pg.HasPrev || pg.HasNext {
			t.Fatalf("pagination for an empty list page=%d = %+v, want page 1 with no pages and no navigation", page, pg)
		}
	}
}

func TestSearchSchemaPublishesPaginationDefaults(t *testing.T) {
	r, _ := newTestEngine(t)
	code, out := doRequest(t, r, "GET", "/api/search/schema", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	pg, _ := out["pagination"].(map[string]any)
	if pg == nil {
		t.Fatalf("pagination missing from %v", out)
	}
	if pg["default_page_size"] != float64(searchDefaultPageSize) || pg["max_page_size"] != float64(searchMaxPageSize) {
		t.Fatalf("pagination = %v, want default %d max %d", pg, searchDefaultPageSize, searchMaxPageSize)
	}
}

// The home console asks for one small aggregate instead of pulling the whole
// file tree and counting it in the browser.
func TestStatsReportsConsoleCounts(t *testing.T) {
	r, db := newTestEngine(t)
	seedFixture(t, db, "a.txt")
	done := model.File{FilePath: "b.txt", FileName: "b.txt", FileSize: 1, FileType: "text/plain", TagDone: true}
	mustCreate(t, db, &done)

	mustCreate(t, db, &model.Config{ConfigName: "test_config", ConfigValue: "v"})

	task := model.AITask{FileID: done.FileID, Status: "running"}
	mustCreate(t, db, &task)
	mustCreate(t, db, &model.AITask{FileID: done.FileID, Status: "done"})
	for _, status := range []string{"pending", "pending", "approved"} {
		mustCreate(t, db, &model.AISuggestion{
			TaskID: task.TaskID, FileID: done.FileID,
			CategoryName: "类型", TagName: "t", ReviewStatus: status,
		})
	}

	code, out := doRequest(t, r, "GET", "/api/stats", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	stats, _ := out["stats"].(map[string]any)
	if stats == nil {
		t.Fatalf("no stats object in %v", out)
	}
	want := map[string]float64{
		"files":               2,
		"done_files":          1,
		"categories":          1,
		"tags":                1,
		"configs":             1,
		"pending_suggestions": 2,
		"running_tasks":       1,
	}
	for key, value := range want {
		if stats[key] != value {
			t.Errorf("stats[%q] = %v, want %v", key, stats[key], value)
		}
	}
}

// Client mistakes and missing resources keep their status: only an unexpected
// failure is a 500.
func TestServiceFailuresUseTheirOwnStatusClass(t *testing.T) {
	r, db := newTestEngine(t)
	seedFixture(t, db, "a.txt")

	cases := []struct {
		name   string
		method string
		target string
		body   string
		want   int
	}{
		{"rename with a separator", "PUT", "/api/files/rename",
			"file_path=a.txt&new_name=sub%2Fb.txt", 400},
		{"tag an unregistered file", "POST", "/api/files/tag",
			"file_path=missing.txt&tag_id=1", 404},
		{"mark an unregistered file done", "POST", "/api/files/done",
			"file_path=missing.txt&done=true", 404},
		{"import a directory", "POST", "/api/files/import",
			"path=" + url.QueryEscape(t.TempDir()), 400},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, out := doRequest(t, r, tc.method, tc.target, tc.body)
			if code != tc.want {
				t.Fatalf("got %d %v, want %d", code, out, tc.want)
			}
			if out["ok"] != false {
				t.Fatalf("envelope ok = %v, want false", out["ok"])
			}
		})
	}
}

// TestHandleSearchReturnsTagDone pins that the search response carries the
// file's completion flag: clients render it without a second detail request.
func TestHandleSearchReturnsTagDone(t *testing.T) {
	r, db := newTestEngine(t)
	mustCreate(t, db, &model.File{
		FilePath: "a.jpg", FileName: "a.jpg", FileSize: 1, FileType: "image/jpeg", TagDone: true,
	})

	body := `{"query":{"logic":"and","conditions":[{"type":"filename","op":"contains","value":"a"}]}}`
	code, out := doJSONRequest(t, r, "POST", "/api/search", body)
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}

	results, _ := out["results"].([]any)
	if len(results) != 1 {
		t.Fatalf("results = %v, want one row", out["results"])
	}
	row, _ := results[0].(map[string]any)
	file, _ := row["file"].(map[string]any)
	if file["tag_done"] != true {
		t.Errorf("tag_done = %v, want true", file["tag_done"])
	}
}

// The search page renders tag paths only; each tag entry must carry the path.
func TestHandleSearchTagsCarryOnlyPaths(t *testing.T) {
	r, db := newTestEngine(t)
	seedFixture(t, db, "a.jpg")

	body := `{"query":{"logic":"and","conditions":[{"type":"filename","op":"contains","value":"a"}]}}`
	code, out := doJSONRequest(t, r, "POST", "/api/search", body)
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}

	results, _ := out["results"].([]any)
	row, _ := results[0].(map[string]any)
	tags, _ := row["tags"].([]any)
	if len(tags) != 1 {
		t.Fatalf("tags = %v, want one entry", row["tags"])
	}
	tag, _ := tags[0].(map[string]any)
	if tag["tag_path"] != "tmp" {
		t.Errorf("tag = %v, want tag_path \"tmp\"", tag)
	}
}

func TestLoadPagedFirstPageNeedsNoReload(t *testing.T) {
	var offsets []int
	rows, pg, err := loadPaged(1, 10, func(offset, limit int) ([]string, int64, error) {
		offsets = append(offsets, offset)
		return []string{"a"}, 25, nil
	})
	if err != nil {
		t.Fatalf("loadPaged: %v", err)
	}
	if len(offsets) != 1 || offsets[0] != 0 {
		t.Errorf("offsets = %v, want one call at 0", offsets)
	}
	if pg.Page != 1 || pg.Total != 25 || pg.TotalPages != 3 || !pg.HasNext {
		t.Errorf("pagination = %+v, want page 1 of 3 with next", pg)
	}
	if len(rows) != 1 || rows[0] != "a" {
		t.Errorf("rows = %v, want [a]", rows)
	}
}

func TestLoadPagedClampsAndReloads(t *testing.T) {
	var offsets []int
	rows, pg, err := loadPaged(5, 10, func(offset, limit int) ([]string, int64, error) {
		offsets = append(offsets, offset)
		if offset == 10 {
			return []string{"k"}, 12, nil
		}
		return nil, 12, nil
	})
	if err != nil {
		t.Fatalf("loadPaged: %v", err)
	}
	if len(offsets) != 2 || offsets[1] != 10 {
		t.Errorf("offsets = %v, want a reload at the clamped offset 10", offsets)
	}
	if pg.Page != 2 || pg.TotalPages != 2 || pg.HasNext {
		t.Errorf("pagination = %+v, want clamped page 2 of 2", pg)
	}
	if len(rows) != 1 || rows[0] != "k" {
		t.Errorf("rows = %v, want the clamped page rows [k]", rows)
	}
}

func TestLoadPagedPropagatesErrors(t *testing.T) {
	sentinel := errors.New("boom")
	if _, _, err := loadPaged(1, 10, func(offset, limit int) ([]string, int64, error) {
		return nil, 0, sentinel
	}); !errors.Is(err, sentinel) {
		t.Errorf("first load error: got %v, want the sentinel", err)
	}
	if _, _, err := loadPaged(5, 10, func(offset, limit int) ([]string, int64, error) {
		if offset == 0 {
			return nil, 25, nil
		}
		return nil, 0, sentinel
	}); !errors.Is(err, sentinel) {
		t.Errorf("reload error: got %v, want the sentinel", err)
	}
}
