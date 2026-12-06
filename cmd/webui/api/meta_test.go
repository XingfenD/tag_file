package api

import (
	"net/http"
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/testdb"
	"github.com/gin-gonic/gin"
)

// GET /api/meta 契约：{ok, msg, meta:{core_version, webui_version}}，
// 版本值即装配 Router 时注入的常量。
func TestMetaReturnsInjectedVersions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testdb.New(t)
	a := app.New(db)
	r := gin.New()
	NewRouter(a.Category, a.Tag, a.File, a.Search, a.Config, a.Export, a.AI, "9.9.9-core", "8.8.8-webui").
		RegisterRoutes(r.Group("/api"))

	code, out := doRequest(t, r, http.MethodGet, "/api/meta", "")
	if code != http.StatusOK {
		t.Fatalf("GET /api/meta status = %d, want 200", code)
	}
	if out["ok"] != true {
		t.Fatalf("GET /api/meta ok = %v, want true (body=%v)", out["ok"], out)
	}
	meta, _ := out["meta"].(map[string]any)
	if meta["core_version"] != "9.9.9-core" || meta["webui_version"] != "8.8.8-webui" {
		t.Errorf("meta = %v, want core_version=9.9.9-core webui_version=8.8.8-webui", meta)
	}
}
