package api

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/model"
	aiSvc "github.com/XingfenD/tag_file/internal/service/ai"
	"github.com/XingfenD/tag_file/internal/testdb"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// findTreeNode walks the JSON tree returned by GET /api/files.
func findTreeNode(t *testing.T, nodes []any, path string) map[string]any {
	t.Helper()
	for _, raw := range nodes {
		n, _ := raw.(map[string]any)
		if n == nil {
			continue
		}
		if n["path"] == path {
			return n
		}
		if children, ok := n["children"].([]any); ok {
			if found := findTreeNode(t, children, path); found != nil {
				return found
			}
		}
	}
	return nil
}

func wantInt(t *testing.T, node map[string]any, key string, want int) {
	t.Helper()
	got, ok := node[key]
	if !ok {
		t.Errorf("%v: missing %s, want %d", node["path"], key, want)
		return
	}
	if got != float64(want) {
		t.Errorf("%v: %s = %v, want %d", node["path"], key, got, want)
	}
}

// Directory aggregates cover the whole subtree: tag count sums descendants,
// file count counts files, and done count counts finished files.
func TestFileTreeAggregatesSubtreeTotals(t *testing.T) {
	r, db := newTestEngine(t)
	seed := []model.File{
		{FilePath: "dir1/dir2/a.mp4", FileName: "a.mp4", FileSize: 1, FileType: "video/mp4", TagCnt: 3, TagDone: true},
		{FilePath: "dir1/b.mp4", FileName: "b.mp4", FileSize: 1, FileType: "video/mp4", TagCnt: 2},
		{FilePath: "root.mp4", FileName: "root.mp4", FileSize: 1, FileType: "video/mp4", TagCnt: 1, TagDone: true},
	}
	for i := range seed {
		mustCreate(t, db, &seed[i])
	}

	code, out := doRequest(t, r, "GET", "/api/files", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	tree, _ := out["tree"].([]any)
	if len(tree) != 2 {
		t.Fatalf("root children = %d, want dir1 and root.mp4", len(tree))
	}

	dir1 := findTreeNode(t, tree, "dir1")
	if dir1 == nil {
		t.Fatal("dir1 not found in tree")
	}
	wantInt(t, dir1, "tag_cnt", 5)
	wantInt(t, dir1, "file_count", 2)
	wantInt(t, dir1, "done_count", 1)

	dir2 := findTreeNode(t, tree, "dir1/dir2")
	if dir2 == nil {
		t.Fatal("dir1/dir2 not found in tree")
	}
	wantInt(t, dir2, "tag_cnt", 3)
	wantInt(t, dir2, "file_count", 1)
	wantInt(t, dir2, "done_count", 1)

	root := findTreeNode(t, tree, "root.mp4")
	if root == nil {
		t.Fatal("root.mp4 not found in tree")
	}
	wantInt(t, root, "tag_cnt", 1)
	if _, ok := root["file_count"]; ok {
		t.Errorf("file leaf must not carry file_count, got %v", root["file_count"])
	}
	if _, ok := root["done_count"]; ok {
		t.Errorf("file leaf must not carry done_count, got %v", root["done_count"])
	}
}

// An empty workspace answers tree: [] rather than null: the file page renders
// its empty state from the array, and a null tree reads as a load failure.
func TestFileTreeEmptyWorkspaceReturnsEmptyArray(t *testing.T) {
	r, _ := newTestEngine(t)

	code, out := doRequest(t, r, "GET", "/api/files", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	tree, ok := out["tree"].([]any)
	if !ok {
		t.Fatalf("tree = %#v, want an empty array", out["tree"])
	}
	if len(tree) != 0 {
		t.Fatalf("tree = %v, want empty", tree)
	}
}

// The file tree carries each indexed file's id: the thumbnails in the tree
// request /api/files/thumb/<id>, and a name alone cannot address a duplicate.
func TestFileTreeLeafCarriesFileID(t *testing.T) {
	r, db := newTestEngine(t)
	f := model.File{FilePath: "pics/a.jpg", FileName: "a.jpg", FileSize: 1, FileType: "image/jpeg"}
	mustCreate(t, db, &f)

	code, out := doRequest(t, r, "GET", "/api/files", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	tree, _ := out["tree"].([]any)
	leaf := findTreeNode(t, tree, "pics/a.jpg")
	if leaf == nil {
		t.Fatal("pics/a.jpg not found in tree")
	}
	if got, _ := leaf["id"].(float64); uint(got) != f.FileID {
		t.Errorf("leaf id = %v, want %d", leaf["id"], f.FileID)
	}
}

func TestExpandDirEmptyReturnsEmptyArrays(t *testing.T) {
	// 空工作区必须是显式的临时目录：workspaceRoot 为空串时 "." 会解析到
	// 进程工作目录（本包源码目录），列出一堆 .go 文件。
	r, _, _ := newWorkspaceEngine(t)

	code, out := doRequest(t, r, "GET", "/api/files/expand?dir=.", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	if unindexed, ok := out["unindexed"].([]any); !ok || len(unindexed) != 0 {
		t.Fatalf("unindexed = %#v, want []", out["unindexed"])
	}
}

// A failed group query is not an empty group list: the page would silently show
// "no groups" for a file that has them.
func TestFileDetailReportsGroupQueryFailure(t *testing.T) {
	r, db := newTestEngine(t)
	seedFixture(t, db, "a.txt")

	if err := db.Migrator().DropTable(&model.TagGroup{}); err != nil {
		t.Fatalf("drop tag_groups: %v", err)
	}

	code, out := doRequest(t, r, "GET", "/api/files/detail/a.txt", "")
	if code != 500 || out["ok"] != false {
		t.Fatalf("got %d %v, want 500 ok=false when the group query fails", code, out)
	}

	msg, _ := out["msg"].(string)
	if msg == "" {
		t.Errorf("msg = %v, want a non-empty client-facing error", out["msg"])
	}
	lower := strings.ToLower(msg)
	if strings.Contains(lower, "tag_groups") || strings.Contains(lower, "no such table") {
		t.Errorf("msg = %q leaks internal error details", msg)
	}
}

// Page parsing is uniform across the API: a malformed page falls back to page 1
// instead of bouncing the client with a 400.
func TestFileDetailClampsInvalidPage(t *testing.T) {
	r, db := newTestEngine(t)
	seedFixture(t, db, "a.txt")

	for _, page := range []string{"abc", "0", "-2"} {
		code, out := doRequest(t, r, "GET", "/api/files/detail/a.txt?page="+page, "")
		if code != 200 || out["ok"] != true {
			t.Errorf("page=%s: got %d %v, want 200 ok=true", page, code, out)
			continue
		}
		detail, _ := out["detail"].(map[string]any)
		pg, _ := detail["pagination"].(map[string]any)
		if pg["page"] != float64(1) {
			t.Errorf("page=%s: pagination page=%v, want 1", page, pg["page"])
		}
	}
}

// An unparseable group id must not silently fall back to the first group: the
// response would claim a group the client never asked for.
func TestFileDetailRejectsInvalidGroupID(t *testing.T) {
	r, db := newTestEngine(t)
	seedFixture(t, db, "a.txt")

	for _, groupID := range []string{"abc", "0", "-1"} {
		code, out := doRequest(t, r, "GET", "/api/files/detail/a.txt?group_id="+groupID, "")
		if code != 400 || out["ok"] != false {
			t.Errorf("group_id=%s: got %d %v, want 400 ok=false", groupID, code, out)
		}
	}
}

// The detail payload carries this file's pending proposals only — approved or
// rejected rows and other files' suggestions never leak in — ordered by id,
// with the matched tag path resolved like the review page does.
func TestFileDetailReturnsOnlyPendingSuggestionsOfTheFile(t *testing.T) {
	r, db := newTestEngine(t)
	fx := seedFixture(t, db, "dir/a.jpg")
	other := seedSuggestionFile(t, db, "dir/b.jpg")

	matched := fx.TagID
	first := model.AISuggestion{
		TaskID: 1, FileID: fx.FileID,
		CategoryName: "类型", TagName: "人像", TagValue: "半身",
		FinalCategoryName: "类型", FinalTagName: "人像", FinalValue: "半身",
		MatchedTagID: &matched, ReviewStatus: aiSvc.ReviewPending,
	}
	mustCreate(t, db, &first)
	seedSuggestion(t, db, fx.FileID, 1, aiSvc.ReviewPending, "风景")
	seedSuggestion(t, db, fx.FileID, 1, aiSvc.ReviewApproved, "已通过")
	seedSuggestion(t, db, fx.FileID, 1, aiSvc.ReviewRejected, "已拒绝")
	seedSuggestion(t, db, other.FileID, 1, aiSvc.ReviewPending, "别的文件")

	code, out := doRequest(t, r, "GET", "/api/files/detail/dir/a.jpg", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	detail, ok := out["detail"].(map[string]any)
	if !ok {
		t.Fatalf("detail = %v, want an object", out["detail"])
	}
	items, ok := detail["pending_suggestions"].([]any)
	if !ok || len(items) != 2 {
		t.Fatalf("pending_suggestions = %v, want 2 pending rows", detail["pending_suggestions"])
	}

	head := items[0].(map[string]any)
	if head["suggestion_id"] != float64(first.SuggestionID) {
		t.Errorf("first suggestion_id = %v, want %d (ordered by id)", head["suggestion_id"], first.SuggestionID)
	}
	if head["file_id"] != float64(fx.FileID) || head["file_path"] != "dir/a.jpg" {
		t.Errorf("first file = %v/%v, want %d/dir/a.jpg", head["file_id"], head["file_path"], fx.FileID)
	}
	if head["final_tag_name"] != "人像" || head["final_value"] != "半身" || head["review_status"] != aiSvc.ReviewPending {
		t.Errorf("first suggestion = %v, want 人像/半身/pending", head)
	}
	if head["matched_tag_id"] != float64(fx.TagID) || head["matched_tag_path"] != "tmp" {
		t.Errorf("matched = %v/%v, want %d/tmp", head["matched_tag_id"], head["matched_tag_path"], fx.TagID)
	}

	tail := items[1].(map[string]any)
	if tail["final_tag_name"] != "风景" {
		t.Errorf("second final_tag_name = %v, want 风景", tail["final_tag_name"])
	}
	if tail["matched_tag_path"] != "" {
		t.Errorf("unmatched row path = %v, want empty", tail["matched_tag_path"])
	}
}

// A file without pending proposals answers with an empty array, never null.
func TestFileDetailPendingSuggestionsIsAlwaysAnArray(t *testing.T) {
	r, db := newTestEngine(t)
	fx := seedFixture(t, db, "dir/plain.jpg")
	seedSuggestion(t, db, fx.FileID, 1, aiSvc.ReviewApproved, "已通过")

	code, out := doRequest(t, r, "GET", "/api/files/detail/dir/plain.jpg", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	detail := out["detail"].(map[string]any)
	items, ok := detail["pending_suggestions"].([]any)
	if !ok || len(items) != 0 {
		t.Fatalf("pending_suggestions = %v, want []", detail["pending_suggestions"])
	}
}

// 与前端 utils.js 的 encodePath 等价：按 / 切段、逐段转义、再拼回。
func escapePath(path string) string {
	parts := strings.Split(path, "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	return strings.Join(parts, "/")
}

func TestFileDetail_PathResolution(t *testing.T) {
	for _, path := range []string{"a.txt", "sub/dir/a.txt", "含 空格.txt", "a%b.txt"} {
		t.Run(path, func(t *testing.T) {
			r, db := newTestEngine(t)
			seedFixture(t, db, path)
			code, out := doRequest(t, r, "GET", "/api/files/detail/"+escapePath(path), "")
			if code != 200 || out["ok"] != true {
				t.Fatalf("got %d %v, want 200 ok=true", code, out)
			}
			detail, _ := out["detail"].(map[string]any)
			file, _ := detail["file"].(map[string]any)
			if file["path"] != path {
				t.Fatalf("path = %v, want %q", file["path"], path)
			}
		})
	}
}

func TestFileDetail_Unindexed(t *testing.T) {
	r, _ := newTestEngine(t)
	code, out := doRequest(t, r, "GET", "/api/files/detail/nope.txt", "")
	if code != 404 || out["ok"] != false {
		t.Fatalf("got %d %v, want 404 ok=false", code, out)
	}
	msg, _ := out["msg"].(string)
	if msg == "" {
		t.Fatalf("msg 为空, want 未注册原因")
	}
}

// newWorkspaceEngine builds the API over an explicit workspace, the way the
// binary does when --source points somewhere other than the process directory.
func newWorkspaceEngine(t *testing.T) (*gin.Engine, string, *gorm.DB) {
	t.Helper()
	ws := t.TempDir()
	db := testdb.New(t)
	a := app.New(db, app.WithWorkspace(ws, filepath.Join(ws, ".tagfile")))
	gin.SetMode(gin.TestMode)
	r := gin.New()
	NewRouter(a.Category, a.Tag, a.File, a.Search, a.Config, a.Export, a.AI, "", "").RegisterRoutes(r.Group("/api"))
	return r, ws, db
}

// Raw preview reads the workspace file, not a file of the same name under the
// process working directory.
func TestFileRawServesFromTheWorkspace(t *testing.T) {
	r, ws, db := newWorkspaceEngine(t)
	if err := os.MkdirAll(filepath.Join(ws, "media"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(ws, "media", "a.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	f := model.File{FilePath: "media/a.txt", FileName: "a.txt", FileSize: 5, FileType: "text/plain"}
	mustCreate(t, db, &f)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/files/raw/1", nil))
	if w.Code != 200 {
		t.Fatalf("raw status = %d, want 200 from the injected workspace", w.Code)
	}
	if cc := w.Header().Get("Cache-Control"); !strings.Contains(cc, "max-age=") {
		t.Errorf("Cache-Control = %q, want private cache lifetime for raw previews", cc)
	}
}

func TestFileRawSetsSecurityHeaders(t *testing.T) {
	r, ws, db := newWorkspaceEngine(t)
	if err := os.MkdirAll(filepath.Join(ws, "media"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	const htmlBody = `<!DOCTYPE html><html><body><script>alert(1)</script></body></html>`
	cases := []struct {
		name      string
		fileType  string
		content   string
		strictCSP bool
		sniffHTML bool
	}{
		{"a.txt", "text/plain", "plain", false, false},
		{"page.html", "text/html", htmlBody, true, false},
		{"vector.svg", "image/svg+xml", `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`, true, false},
		{"ext.svg", "application/octet-stream", `<svg xmlns="http://www.w3.org/2000/svg"></svg>`, true, false},
		{"note.xml", "application/xml", `<?xml version="1.0"?><root/>`, true, false},
		{"unknown", "application/octet-stream", htmlBody, true, true},
	}
	for _, tc := range cases {
		if err := os.WriteFile(filepath.Join(ws, "media", tc.name), []byte(tc.content), 0o644); err != nil {
			t.Fatalf("write %s: %v", tc.name, err)
		}
		f := model.File{FilePath: "media/" + tc.name, FileName: tc.name, FileSize: int64(len(tc.content)), FileType: tc.fileType}
		mustCreate(t, db, &f)

		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/files/raw/%d", f.FileID), nil))
		if w.Code != http.StatusOK {
			t.Fatalf("%s: raw status = %d, want 200", tc.name, w.Code)
		}
		if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("%s: X-Content-Type-Options = %q, want nosniff", tc.name, got)
		}
		if tc.sniffHTML && !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("%s: Content-Type = %q, want ServeContent sniffed text/html", tc.name, w.Header().Get("Content-Type"))
		}
		csp := w.Header().Get("Content-Security-Policy")
		if tc.strictCSP {
			if !strings.Contains(csp, "default-src 'none'") {
				t.Errorf("%s: Content-Security-Policy = %q, want default-src 'none'", tc.name, csp)
			}
		} else if csp != "" && !strings.Contains(csp, "default-src 'none'") {
			t.Errorf("%s: Content-Security-Policy = %q, want any sent policy to be strict", tc.name, csp)
		}
	}
}

func TestFileThumbDownscalesCachesAndValidates(t *testing.T) {
	r, ws, db := newWorkspaceEngine(t)
	if err := os.MkdirAll(filepath.Join(ws, "media"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	img := image.NewRGBA(image.Rect(0, 0, 800, 400))
	for y := 0; y < 400; y++ {
		for x := 0; x < 800; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 30, G: 110, B: 210, A: 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	if err := os.WriteFile(filepath.Join(ws, "media", "big.png"), pngBuf.Bytes(), 0o644); err != nil {
		t.Fatalf("write png: %v", err)
	}
	if err := os.WriteFile(filepath.Join(ws, "media", "note.txt"), []byte("plain"), 0o644); err != nil {
		t.Fatalf("write txt: %v", err)
	}
	if err := os.WriteFile(filepath.Join(ws, "media", "vector.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`), 0o644); err != nil {
		t.Fatalf("write svg: %v", err)
	}

	imgFile := model.File{FilePath: "media/big.png", FileName: "big.png", FileSize: int64(pngBuf.Len()), FileType: "image/png"}
	txtFile := model.File{FilePath: "media/note.txt", FileName: "note.txt", FileSize: 5, FileType: "text/plain"}
	svgFile := model.File{FilePath: "media/vector.svg", FileName: "vector.svg", FileSize: 47, FileType: "image/svg+xml"}
	ghostFile := model.File{FilePath: "media/missing.png", FileName: "missing.png", FileSize: 10, FileType: "image/png"}
	mustCreate(t, db, &imgFile)
	mustCreate(t, db, &txtFile)
	mustCreate(t, db, &svgFile)
	mustCreate(t, db, &ghostFile)

	// Default thumbnail downscales 800x400 to 128x64 JPEG with cache headers.
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/files/thumb/%d", imgFile.FileID), nil))
	if w.Code != http.StatusOK {
		t.Fatalf("thumb status = %d body=%s, want 200", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); ct != "image/jpeg" {
		t.Fatalf("Content-Type = %q, want image/jpeg", ct)
	}
	if cc := w.Header().Get("Cache-Control"); !strings.Contains(cc, "max-age=86400") {
		t.Errorf("Cache-Control = %q, want max-age=86400", cc)
	}
	if w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", w.Header().Get("X-Content-Type-Options"))
	}
	etag := w.Header().Get("ETag")
	if etag == "" {
		t.Fatal("ETag header missing")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(w.Body.Bytes()))
	if err != nil {
		t.Fatalf("decode thumb: %v", err)
	}
	if cfg.Width != 128 || cfg.Height != 64 {
		t.Fatalf("thumb dims = %dx%d, want 128x64", cfg.Width, cfg.Height)
	}

	// Matching If-None-Match short-circuits to 304 Not Modified.
	req304 := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/files/thumb/%d", imgFile.FileID), nil)
	req304.Header.Set("If-None-Match", etag)
	w304 := httptest.NewRecorder()
	r.ServeHTTP(w304, req304)
	if w304.Code != http.StatusNotModified || w304.Body.Len() != 0 {
		t.Fatalf("304 status=%d len=%d, want 304 empty body", w304.Code, w304.Body.Len())
	}

	// Whitelisted size=256 is accepted; arbitrary size is rejected with 400.
	w256 := httptest.NewRecorder()
	r.ServeHTTP(w256, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/files/thumb/%d?s=256", imgFile.FileID), nil))
	if w256.Code != http.StatusOK {
		t.Fatalf("s=256 status = %d, want 200", w256.Code)
	}
	cfg256, _, err := image.DecodeConfig(bytes.NewReader(w256.Body.Bytes()))
	if err != nil || cfg256.Width != 256 || cfg256.Height != 128 {
		t.Fatalf("s=256 dims = %dx%d err=%v, want 256x128", cfg256.Width, cfg256.Height, err)
	}
	if code, _ := doRequest(t, r, http.MethodGet, fmt.Sprintf("/api/files/thumb/%d?s=999", imgFile.FileID), ""); code != http.StatusBadRequest {
		t.Fatalf("s=999 status = %d, want 400", code)
	}

	// SVG passes through with CSP isolation.
	wSVG := httptest.NewRecorder()
	r.ServeHTTP(wSVG, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/files/thumb/%d", svgFile.FileID), nil))
	if wSVG.Code != http.StatusOK || wSVG.Header().Get("Content-Type") != "image/svg+xml" {
		t.Fatalf("svg status=%d ct=%q, want 200 image/svg+xml", wSVG.Code, wSVG.Header().Get("Content-Type"))
	}
	if wSVG.Header().Get("Content-Security-Policy") == "" {
		t.Errorf("SVG thumbnail missing Content-Security-Policy")
	}

	// Non-image, missing on disk, and unknown DB id map through respondServiceErr.
	if code, _ := doRequest(t, r, http.MethodGet, fmt.Sprintf("/api/files/thumb/%d", txtFile.FileID), ""); code != http.StatusBadRequest {
		t.Fatalf("txt status = %d, want 400", code)
	}
	if code, _ := doRequest(t, r, http.MethodGet, fmt.Sprintf("/api/files/thumb/%d", ghostFile.FileID), ""); code != http.StatusNotFound {
		t.Fatalf("missing disk file status = %d, want 404", code)
	}
	if code, _ := doRequest(t, r, http.MethodGet, "/api/files/thumb/99999", ""); code != http.StatusNotFound {
		t.Fatalf("unknown id status = %d, want 404", code)
	}
}

func doRequestRaw(t *testing.T, r *gin.Engine, req *http.Request) (int, string) {
	t.Helper()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w.Code, w.Body.String()
}

func newRequestWithBody(target, contentType string, body *bytes.Buffer) *http.Request {
	req := httptest.NewRequest(http.MethodPost, target, body)
	req.Header.Set("Content-Type", contentType)
	return req
}

// An uploaded file lands in the workspace, not in the process directory.
func TestImportUploadWritesIntoTheWorkspace(t *testing.T) {
	r, ws, _ := newWorkspaceEngine(t)
	t.Chdir(t.TempDir())

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "pic.jpg")
	if err != nil {
		t.Fatalf("form file: %v", err)
	}
	if _, err := part.Write([]byte("jpeg-bytes")); err != nil {
		t.Fatalf("write part: %v", err)
	}
	mw.Close()

	code, msg := doRequestRaw(t, r, newRequestWithBody("/api/files/import", mw.FormDataContentType(), &body))
	if code != 200 {
		t.Fatalf("import status = %d body=%s, want 200", code, msg)
	}
	if _, err := os.Stat(filepath.Join(ws, "pic.jpg")); err != nil {
		t.Errorf("uploaded file not in the workspace: %v", err)
	}
	if _, err := os.Stat("pic.jpg"); err == nil {
		t.Error("uploaded file landed in the process working directory")
	}
}

// A blank upload filename is a client error, not a conflict, and must not leave
// a staged file behind.
func TestImportUploadRejectsBlankFilename(t *testing.T) {
	r, ws, _ := newWorkspaceEngine(t)

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "")
	if err != nil {
		t.Fatalf("form file: %v", err)
	}
	if _, err := part.Write([]byte("x")); err != nil {
		t.Fatalf("write part: %v", err)
	}
	mw.Close()

	code, msg := doRequestRaw(t, r, newRequestWithBody("/api/files/import", mw.FormDataContentType(), &body))
	if code != http.StatusBadRequest {
		t.Fatalf("import status = %d body=%s, want 400", code, msg)
	}
	entries, err := os.ReadDir(ws)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("blank upload left files behind: %v", entries)
	}
}

func TestRandomRoute_PrefersUndoneFiles(t *testing.T) {
	r, db := newTestEngine(t)
	f := seedFixture(t, db, "todo.txt")
	mustCreate(t, db, &model.File{
		FilePath: "done.txt", FileName: "done.txt", FileSize: 3, FileType: "text/plain", TagDone: true,
	})

	code, out := doRequest(t, r, "GET", "/api/files/random", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	file, _ := out["file"].(map[string]any)
	if file == nil || file["path"] != f.Path {
		t.Fatalf("file = %v, want todo.txt", file)
	}
	if out["pool_total"] != float64(1) || out["remaining"] != float64(1) {
		t.Fatalf("pool = total %v remaining %v, want 1/1", out["pool_total"], out["remaining"])
	}
	if out["max_exclude"] != float64(maxRandomExclude) {
		t.Fatalf("max_exclude = %v, want %d", out["max_exclude"], maxRandomExclude)
	}
}

func TestRandomRoute_RejectsUnknownScope(t *testing.T) {
	r, db := newTestEngine(t)
	seedFixture(t, db, "todo.txt")

	code, out := doRequest(t, r, "GET", "/api/files/random?scope=nonsense", "")
	if code != 400 || out["ok"] != false {
		t.Fatalf("got %d %v, want 400 ok=false", code, out)
	}
}

func TestUntagFile_QueryParams(t *testing.T) {
	r, db := newTestEngine(t)
	f := seedFixture(t, db, "a.txt")
	target := fmt.Sprintf("/api/files/tag?file_path=%s&tag_id=%d", f.Path, f.TagID)
	code, out := doRequest(t, r, "DELETE", target, "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	var n int64
	db.Model(&model.TagGroupTag{}).Where("group_id = ?", f.DefaultGroup).Count(&n)
	if n != 0 {
		t.Fatalf("tag association still present: %d", n)
	}
}

func TestRemoveGroup_QueryParams(t *testing.T) {
	r, db := newTestEngine(t)
	f := seedFixture(t, db, "a.txt")
	target := fmt.Sprintf("/api/files/group/%d?file_path=%s", f.ExtraGroup, f.Path)
	code, out := doRequest(t, r, "DELETE", target, "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	var n int64
	db.Model(&model.TagGroup{}).Where("group_id = ?", f.ExtraGroup).Count(&n)
	if n != 0 {
		t.Fatalf("group still present: %d", n)
	}
}

func TestRemoveTagValue_QueryParams(t *testing.T) {
	r, db := newTestEngine(t)
	f := seedFixture(t, db, "a.txt")
	code, out := doRequest(t, r, "DELETE", fmt.Sprintf("/api/tags/values?tag_id=%d&value=v1", f.TagID), "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	var n int64
	db.Model(&model.TagValue{}).Where("tag_id = ?", f.TagID).Count(&n)
	if n != 0 {
		t.Fatalf("tag value still present: %d", n)
	}
}

func TestDeleteEndpoints_MissingParams(t *testing.T) {
	r, db := newTestEngine(t)
	f := seedFixture(t, db, "a.txt")
	cases := []struct {
		name   string
		target string
	}{
		{"untag", "/api/files/tag"},
		{"group", fmt.Sprintf("/api/files/group/%d", f.ExtraGroup)},
		{"value", "/api/tags/values"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, out := doRequest(t, r, "DELETE", tc.target, "")
			if code != 400 || out["ok"] != false {
				t.Fatalf("got %d %v, want 400 ok=false", code, out)
			}
		})
	}
}

func TestUpdateTagValue_PutSucceeds(t *testing.T) {
	r, db := newTestEngine(t)
	f := seedFixture(t, db, "a.txt")
	var assoc model.TagGroupTag
	if err := db.Where("group_id = ?", f.DefaultGroup).First(&assoc).Error; err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf("id=%d&value=v2", assoc.ID)
	code, out := doRequest(t, r, "PUT", "/api/files/tag", body)
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	var got model.TagGroupTag
	if err := db.First(&got, assoc.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.TagValue != "v2" {
		t.Fatalf("tag_value = %q, want v2", got.TagValue)
	}
}
