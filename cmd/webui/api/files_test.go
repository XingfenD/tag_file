package api

import (
	"bytes"
	"fmt"
	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/model"
	aiSvc "github.com/XingfenD/tag_file/internal/service/ai"
	"github.com/XingfenD/tag_file/internal/testdb"
	"github.com/gin-gonic/gin"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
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

// The directory aggregates are computed in one post-order pass
// (computeDirStats): a directory's tag count is the sum of its subtree, its
// file count every file underneath, and its done count only the finished ones.
func TestFileTreeAggregatesSubtreeTotals(t *testing.T) {
	r := newTestEngine(t)
	seed := []model.File{
		{FilePath: "dir1/dir2/a.mp4", FileName: "a.mp4", FileSize: 1, FileType: "video/mp4", TagCnt: 3, TagDone: true},
		{FilePath: "dir1/b.mp4", FileName: "b.mp4", FileSize: 1, FileType: "video/mp4", TagCnt: 2},
		{FilePath: "root.mp4", FileName: "root.mp4", FileSize: 1, FileType: "video/mp4", TagCnt: 1, TagDone: true},
	}
	for i := range seed {
		mustCreate(t, testDB, &seed[i])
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
	r := newTestEngine(t)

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
// request /api/files/raw/<id>, and a name alone cannot address a duplicate.
func TestFileTreeLeafCarriesFileID(t *testing.T) {
	r := newTestEngine(t)
	f := model.File{FilePath: "pics/a.jpg", FileName: "a.jpg", FileSize: 1, FileType: "image/jpeg"}
	mustCreate(t, testDB, &f)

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
	r, _ := newWorkspaceEngine(t)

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
	r := newTestEngine(t)
	seedFixture(t, "a.txt")

	if err := testDB.Migrator().DropTable(&model.TagGroup{}); err != nil {
		t.Fatalf("drop tag_groups: %v", err)
	}

	code, out := doRequest(t, r, "GET", "/api/files/detail/a.txt", "")
	if code != 500 || out["ok"] != false {
		t.Fatalf("got %d %v, want 500 ok=false when the group query fails", code, out)
	}
}

// Page parsing is uniform across the API: a malformed page falls back to page 1
// instead of bouncing the client with a 400.
func TestFileDetailClampsInvalidPage(t *testing.T) {
	r := newTestEngine(t)
	seedFixture(t, "a.txt")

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
	r := newTestEngine(t)
	seedFixture(t, "a.txt")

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
	r := newTestEngine(t)
	fx := seedFixture(t, "dir/a.jpg")
	other := seedSuggestionFile(t, "dir/b.jpg")

	matched := fx.TagID
	first := model.AISuggestion{
		TaskID: 1, FileID: fx.FileID,
		CategoryName: "类型", TagName: "人像", TagValue: "半身",
		FinalCategoryName: "类型", FinalTagName: "人像", FinalValue: "半身",
		MatchedTagID: &matched, ReviewStatus: aiSvc.ReviewPending,
	}
	mustCreate(t, testDB, &first)
	seedSuggestion(t, fx.FileID, 1, aiSvc.ReviewPending, "风景")
	seedSuggestion(t, fx.FileID, 1, aiSvc.ReviewApproved, "已通过")
	seedSuggestion(t, fx.FileID, 1, aiSvc.ReviewRejected, "已拒绝")
	seedSuggestion(t, other.FileID, 1, aiSvc.ReviewPending, "别的文件")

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
	r := newTestEngine(t)
	fx := seedFixture(t, "dir/plain.jpg")
	seedSuggestion(t, fx.FileID, 1, aiSvc.ReviewApproved, "已通过")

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
			r := newTestEngine(t)
			seedFixture(t, path)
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
	r := newTestEngine(t)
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
func newWorkspaceEngine(t *testing.T) (*gin.Engine, string) {
	t.Helper()
	ws := t.TempDir()
	testDB = testdb.New(t)
	a := app.New(testDB, app.WithWorkspace(ws, filepath.Join(ws, ".tagfile")))
	gin.SetMode(gin.TestMode)
	r := gin.New()
	NewRouter(a.Category, a.Tag, a.File, a.Search, a.Config, a.Export, a.AI).RegisterRoutes(r.Group("/api"))
	return r, ws
}

// Raw preview reads the workspace file, not a file of the same name under the
// process working directory.
func TestFileRawServesFromTheWorkspace(t *testing.T) {
	r, ws := newWorkspaceEngine(t)
	if err := os.MkdirAll(filepath.Join(ws, "media"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(ws, "media", "a.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	f := model.File{FilePath: "media/a.txt", FileName: "a.txt", FileSize: 5, FileType: "text/plain"}
	mustCreate(t, testDB, &f)

	code, _ := doRawRequest(t, r, "/api/files/raw/1")
	if code != 200 {
		t.Fatalf("raw status = %d, want 200 from the injected workspace", code)
	}
}

func doRawRequest(t *testing.T, r *gin.Engine, target string) (int, string) {
	t.Helper()
	return doRequestRaw(t, r, httptest.NewRequest(http.MethodGet, target, nil))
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
	r, ws := newWorkspaceEngine(t)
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
	r, ws := newWorkspaceEngine(t)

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
	r := newTestEngine(t)
	f := seedFixture(t, "todo.txt")
	mustCreate(t, testDB, &model.File{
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
}

func TestRandomRoute_ExclusionExhaustsPool(t *testing.T) {
	r := newTestEngine(t)
	f := seedFixture(t, "todo.txt")

	code, out := doRequest(t, r, "GET", fmt.Sprintf("/api/files/random?exclude=%d", f.FileID), "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	if out["exhausted"] != true {
		t.Errorf("exhausted = %v, want true", out["exhausted"])
	}
	if out["remaining"] != float64(0) {
		t.Errorf("remaining = %v, want 0", out["remaining"])
	}
	file, _ := out["file"].(map[string]any)
	if file == nil || file["path"] != f.Path {
		t.Fatalf("expected a redraw of todo.txt, got %v", file)
	}
}

func TestRandomRoute_RejectsUnknownScope(t *testing.T) {
	r := newTestEngine(t)
	seedFixture(t, "todo.txt")

	code, out := doRequest(t, r, "GET", "/api/files/random?scope=nonsense", "")
	if code != 400 || out["ok"] != false {
		t.Fatalf("got %d %v, want 400 ok=false", code, out)
	}
}

func TestUntagFile_QueryParams(t *testing.T) {
	r := newTestEngine(t)
	f := seedFixture(t, "a.txt")
	target := fmt.Sprintf("/api/files/tag?file_path=%s&tag_id=%d", f.Path, f.TagID)
	code, out := doRequest(t, r, "DELETE", target, "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	var n int64
	testDB.Model(&model.TagGroupTag{}).Where("group_id = ?", f.DefaultGroup).Count(&n)
	if n != 0 {
		t.Fatalf("tag association still present: %d", n)
	}
}

func TestRemoveGroup_QueryParams(t *testing.T) {
	r := newTestEngine(t)
	f := seedFixture(t, "a.txt")
	target := fmt.Sprintf("/api/files/group/%d?file_path=%s", f.ExtraGroup, f.Path)
	code, out := doRequest(t, r, "DELETE", target, "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	var n int64
	testDB.Model(&model.TagGroup{}).Where("group_id = ?", f.ExtraGroup).Count(&n)
	if n != 0 {
		t.Fatalf("group still present: %d", n)
	}
}

func TestRemoveTagValue_QueryParams(t *testing.T) {
	r := newTestEngine(t)
	f := seedFixture(t, "a.txt")
	code, out := doRequest(t, r, "DELETE", "/api/tags/values?tag_name=tmp&value=v1", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	var n int64
	testDB.Model(&model.TagValue{}).Where("tag_id = ?", f.TagID).Count(&n)
	if n != 0 {
		t.Fatalf("tag value still present: %d", n)
	}
}

func TestDeleteEndpoints_MissingParams(t *testing.T) {
	r := newTestEngine(t)
	f := seedFixture(t, "a.txt")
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

func TestTagFile_PostStillWorks(t *testing.T) {
	r := newTestEngine(t)
	f := seedFixture(t, "a.txt")
	// TagFile 拒绝重复关联，先清掉 fixture 预置的那条，才能验证 POST 本身。
	if err := testDB.Where("group_id = ?", f.DefaultGroup).Delete(&model.TagGroupTag{}).Error; err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf("file_path=%s&tag_id=%d", f.Path, f.TagID)
	code, out := doRequest(t, r, "POST", "/api/files/tag", body)
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
}

func TestUpdateTagValue_PutStillWorks(t *testing.T) {
	r := newTestEngine(t)
	f := seedFixture(t, "a.txt")
	var assoc model.TagGroupTag
	if err := testDB.Where("group_id = ?", f.DefaultGroup).First(&assoc).Error; err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf("id=%d&value=v2", assoc.ID)
	code, out := doRequest(t, r, "PUT", "/api/files/tag", body)
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	var got model.TagGroupTag
	if err := testDB.First(&got, assoc.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.TagValue != "v2" {
		t.Fatalf("tag_value = %q, want v2", got.TagValue)
	}
}
