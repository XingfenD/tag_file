package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
func newTestEngine(t *testing.T) *gin.Engine {
	t.Helper()
	testDB = testdb.New(t)
	return newEngine(app.New(testDB))
}

// newTestEngineWithBlocks adds fixture blocks to the app's registry before
// routing, so schema tests can exercise extra descriptors.
func newTestEngineWithBlocks(t *testing.T, blocks ...configschema.ConfigBlockDescriptor) *gin.Engine {
	t.Helper()
	testDB = testdb.New(t)
	a := app.New(testDB)
	for _, b := range blocks {
		a.Registry.RegisterBlock(b)
	}
	return newEngine(a)
}

func newEngine(a *app.App) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	NewRouter(a.Category, a.Tag, a.File, a.Search, a.Config, a.Export, a.AI).RegisterRoutes(r.Group("/api"))
	return r
}

// testDB backs the engine built by the most recent newTestEngine call, so
// seeding helpers reach the same database the handlers under test use.
var testDB *gorm.DB

func doRequest(t *testing.T, r *gin.Engine, method, target, body string) (int, map[string]any) {
	t.Helper()
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, target, nil)
	} else {
		req = httptest.NewRequest(method, target, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s %s: %v (body=%s)", method, target, err, w.Body.String())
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
func seedFixture(t *testing.T, path string) fixture {
	t.Helper()
	db := testDB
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
