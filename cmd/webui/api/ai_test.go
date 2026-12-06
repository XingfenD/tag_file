package api

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/XingfenD/tag_file/internal/model"
	aiSvc "github.com/XingfenD/tag_file/internal/service/ai"
	"gorm.io/gorm"
)

// readSSEBlock reads one blank-line-terminated SSE block. The request context's
// deadline bounds every read, so a handler that never pushes fails the test
// instead of hanging it.
func readSSEBlock(t *testing.T, r *bufio.Reader) string {
	t.Helper()
	var lines []string
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatalf("read SSE: %v (so far %q)", err, strings.Join(lines, "\n"))
		}
		line = strings.TrimRight(line, "\n")
		if line == "" {
			return strings.Join(lines, "\n")
		}
		lines = append(lines, line)
	}
}

// GET /api/ai/media/exts 是前端识别清单的唯一供数方：信封里的清单必须与
// ai.MediaExts 一致，且每个扩展名都真的过得了 IsMediaFile 闸门。
func TestMediaExtsEndpoint(t *testing.T) {
	r, _ := newTestEngine(t)
	code, out := doRequest(t, r, "GET", "/api/ai/media/exts", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("media exts: got %d %v, want 200 ok=true", code, out)
	}
	images, videos := aiSvc.MediaExts()
	wantImages := make([]any, len(images))
	for i, ext := range images {
		wantImages[i] = ext
		if kind, ok := aiSvc.IsMediaFile("x." + ext); !ok || kind != "image" {
			t.Errorf("image %q 过不了 IsMediaFile 闸门", ext)
		}
	}
	wantVideos := make([]any, len(videos))
	for i, ext := range videos {
		wantVideos[i] = ext
		if kind, ok := aiSvc.IsMediaFile("x." + ext); !ok || kind != "video" {
			t.Errorf("video %q 过不了 IsMediaFile 闸门", ext)
		}
	}
	if got := listOf(out, "image"); !reflect.DeepEqual(got, wantImages) {
		t.Errorf("image = %v, want %v", got, wantImages)
	}
	if got := listOf(out, "video"); !reflect.DeepEqual(got, wantVideos) {
		t.Errorf("video = %v, want %v", got, wantVideos)
	}
}

// 端到端钉住推送链路：连接即收到初始 change（重连补齐语义），随后一次真实的
// enqueue 变更必须在保活间隔之外立刻再推一个 change——证明走的是 hub 广播，
// 不是 ticker。
func TestAIEvents_InitialEventAndPushOnEnqueue(t *testing.T) {
	r, db := newTestEngine(t)
	mustCreate(t, db, &model.File{FilePath: "clip.mp4", FileName: "clip.mp4", FileType: "video/mp4"})

	srv := httptest.NewServer(r)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/ai/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("Content-Type = %q, want text/event-stream", ct)
	}

	reader := bufio.NewReader(resp.Body)
	if block := readSSEBlock(t, reader); block != "retry: 3000" {
		t.Fatalf("first block = %q, want retry: 3000", block)
	}
	if block := readSSEBlock(t, reader); !strings.HasPrefix(block, "event: change\n") {
		t.Fatalf("initial block = %q, want event: change", block)
	}

	// 无 worker 运行, enqueue 只建行即返回; 变更信号由此进 hub。
	form := url.Values{"paths": {"clip.mp4"}}
	postResp, err := http.PostForm(srv.URL+"/api/ai/tasks", form)
	if err != nil {
		t.Fatal(err)
	}
	postResp.Body.Close()
	if postResp.StatusCode != 200 {
		t.Fatalf("enqueue status = %d, want 200", postResp.StatusCode)
	}

	if block := readSSEBlock(t, reader); !strings.HasPrefix(block, "event: change\n") {
		t.Fatalf("push block = %q, want event: change", block)
	}
}

// Idle ticks emit SSE comments, not change events, so open connections stay
// alive without triggering client refetches.
func TestHandleAIEvents_IdleKeepaliveIsComment(t *testing.T) {
	prev := aiEventsHeartbeat
	aiEventsHeartbeat = 20 * time.Millisecond
	t.Cleanup(func() { aiEventsHeartbeat = prev })

	r, _ := newTestEngine(t)
	srv := httptest.NewServer(r)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/ai/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	reader := bufio.NewReader(resp.Body)
	if block := readSSEBlock(t, reader); block != "retry: 3000" {
		t.Fatalf("first block = %q, want retry: 3000", block)
	}
	if block := readSSEBlock(t, reader); !strings.HasPrefix(block, "event: change\n") {
		t.Fatalf("initial block = %q, want event: change", block)
	}
	if block := readSSEBlock(t, reader); block != ": keepalive" {
		t.Fatalf("idle block = %q, want : keepalive", block)
	}
}

// seedTask 直写一行识别任务，返回其主键。
func seedTask(t *testing.T, db *gorm.DB, fileID uint, status string, sourceTaskID uint, refineStatus string) uint {
	t.Helper()
	task := model.AITask{FileID: fileID, Status: status, SourceTaskID: sourceTaskID, RefineStatus: refineStatus}
	mustCreate(t, db, &task)
	return task.TaskID
}

// seedOutput 直写一帧识图原文，挂在 taskID 行下。
func seedOutput(t *testing.T, db *gorm.DB, taskID, fileID uint, frameIndex int, rawText string) {
	t.Helper()
	mustCreate(t, db, &model.AIFrameOutput{TaskID: taskID, FileID: fileID, FrameIndex: frameIndex, RawText: rawText})
}

// itemsByTaskID 把任务列表信封按 task_id 归档，让断言不依赖行序。
func itemsByTaskID(t *testing.T, out map[string]any) map[uint]map[string]any {
	t.Helper()
	items := listOf(out, "items")
	if items == nil {
		t.Fatalf("response has no items array: %v", out)
	}
	byID := make(map[uint]map[string]any, len(items))
	for _, raw := range items {
		m := mapOf(raw)
		if m == nil {
			t.Fatalf("item is not an object: %#v", raw)
		}
		id, ok := m["task_id"].(float64)
		if !ok {
			t.Fatalf("item task_id = %#v, want JSON number", m["task_id"])
		}
		byID[uint(id)] = m
	}
	return byID
}

func wantBool(t *testing.T, m map[string]any, key string, want bool) {
	t.Helper()
	got, ok := m[key].(bool)
	if !ok || got != want {
		t.Fatalf("%s = %#v, want %v (item=%v)", key, m[key], want, m)
	}
}

func wantNum(t *testing.T, m map[string]any, key string, want uint) {
	t.Helper()
	got, ok := m[key].(float64)
	if !ok || uint(got) != want {
		t.Fatalf("%s = %#v, want %d (item=%v)", key, m[key], want, m)
	}
}

func wantStr(t *testing.T, m map[string]any, key, want string) {
	t.Helper()
	got, ok := m[key].(string)
	if !ok || got != want {
		t.Fatalf("%s = %#v, want %q (item=%v)", key, m[key], want, m)
	}
}

// TestListAITasks_RefineFields 钉住列表信封的四个字段：source_task_id/refine_status
// 逐行透传，has_raw 走源解析（重整理任务按源任务判定），can_refine 是 has_raw 与
// 服务器侧整理端点开关的合取。
func TestListAITasks_RefineFields(t *testing.T) {
	r, db := newTestEngine(t)

	f := model.File{FilePath: "clip.mp4", FileName: "clip.mp4", FileType: "video/mp4"}
	mustCreate(t, db, &f)

	withRaw := seedTask(t, db, f.FileID, aiSvc.TaskDone, 0, "")
	seedOutput(t, db, withRaw, f.FileID, 0, "raw-a0")
	seedOutput(t, db, withRaw, f.FileID, 1, "raw-a1")
	noRaw := seedTask(t, db, f.FileID, aiSvc.TaskDone, 0, "")
	// 重整理任务自己不存原文，has_raw 必须由源任务解析出来。
	refine := seedTask(t, db, f.FileID, aiSvc.TaskDone, withRaw, aiSvc.RefineDone)

	code, out := doRequest(t, r, "GET", "/api/ai/tasks", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("list: got %d %v, want 200 ok=true", code, out)
	}
	byID := itemsByTaskID(t, out)
	if len(byID) != 3 {
		t.Fatalf("got %d items, want 3", len(byID))
	}

	item := byID[withRaw]
	if item == nil {
		t.Fatalf("task %d missing from items", withRaw)
	}
	wantNum(t, item, "source_task_id", 0)
	wantStr(t, item, "refine_status", "")
	wantBool(t, item, "has_raw", true)

	item = byID[noRaw]
	if item == nil {
		t.Fatalf("task %d missing from items", noRaw)
	}
	wantBool(t, item, "has_raw", false)

	item = byID[refine]
	if item == nil {
		t.Fatalf("task %d missing from items", refine)
	}
	wantNum(t, item, "source_task_id", withRaw)
	wantStr(t, item, "refine_status", aiSvc.RefineDone)
	wantBool(t, item, "has_raw", true)

	// 默认态整理端点 off：has_raw 只回答库里有没有原文，「重新整理」的门必须由
	// 服务器侧的 can_refine 把 off 也算进去——否则 off 模式的每一行都挂着一个
	// 点必被拒的按钮。
	wantBool(t, byID[withRaw], "can_refine", false)
	wantBool(t, byID[noRaw], "can_refine", false)
	wantBool(t, byID[refine], "can_refine", false)

	// 配置端点+模型后重取同一页：can_refine 随 has_raw 走，没有原文的行照旧 false。
	mustCreate(t, db, &model.Config{ConfigName: aiSvc.KeyRefineProvider, ConfigValue: aiSvc.ProviderOpenAI})
	mustCreate(t, db, &model.Config{ConfigName: aiSvc.KeyRefineOpenAIModel, ConfigValue: "gpt-4o"})

	code, out = doRequest(t, r, "GET", "/api/ai/tasks", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("list after refine config: got %d %v, want 200 ok=true", code, out)
	}
	byID = itemsByTaskID(t, out)
	wantBool(t, byID[withRaw], "can_refine", true)
	wantBool(t, byID[noRaw], "can_refine", false)
	wantBool(t, byID[refine], "can_refine", true)
}

// TestRefineEndpoint checks parameter validation, one status mapping per serr
// kind, and enqueueing a queued refine task linked to the source task. The full
// guard matrix (which condition yields NotFound vs Conflict) lives in the
// service-layer test; here only the HTTP mapping is pinned.
func TestRefineEndpoint(t *testing.T) {
	r, db := newTestEngine(t)

	f := model.File{FilePath: "clip.mp4", FileName: "clip.mp4", FileType: "video/mp4"}
	mustCreate(t, db, &f)
	taskID := seedTask(t, db, f.FileID, aiSvc.TaskDone, 0, "")

	wantErrEnvelope := func(label string, code int, out map[string]any, wantCode int) {
		t.Helper()
		msg, _ := out["msg"].(string)
		if code != wantCode || out["ok"] != false || msg == "" {
			t.Fatalf("%s: got %d %v, want %d ok=false with non-empty msg", label, code, out, wantCode)
		}
	}

	for _, bad := range []string{"", "0", "abc"} {
		code, out := doRequest(t, r, "POST", "/api/ai/tasks/refine", "task_id="+bad)
		wantErrEnvelope("task_id="+bad, code, out, 400)
	}

	// Unknown task id → 404 NotFound; done task with no stored raws → 409 Conflict.
	code, out := doRequest(t, r, "POST", "/api/ai/tasks/refine", "task_id=4242")
	wantErrEnvelope("unknown id", code, out, 404)

	code, out = doRequest(t, r, "POST", "/api/ai/tasks/refine", fmt.Sprintf("task_id=%d", taskID))
	wantErrEnvelope("no-raws guard", code, out, 409)
	seedOutput(t, db, taskID, f.FileID, 0, "raw-0")

	mustCreate(t, db, &model.Config{ConfigName: aiSvc.KeyRefineProvider, ConfigValue: aiSvc.ProviderOpenAI})

	code, out = doRequest(t, r, "POST", "/api/ai/tasks/refine", fmt.Sprintf("task_id=%d", taskID))
	if code != 200 || out["ok"] != true {
		t.Fatalf("success: got %d %v, want 200 ok=true", code, out)
	}

	var created []model.AITask
	if err := db.Where("source_task_id = ?", taskID).Find(&created).Error; err != nil {
		t.Fatal(err)
	}
	if len(created) != 1 {
		t.Fatalf("queued refine rows for source %d = %d, want 1", taskID, len(created))
	}
	if created[0].Status != aiSvc.TaskQueued || created[0].FileID != f.FileID {
		t.Fatalf("new task = %+v, want queued on file %d", created[0], f.FileID)
	}
}

// TestRawEndpoint 钉 GET /api/ai/tasks/:id/raw：帧序、源解析、items 非 nil、
// 未知 id 报「不存在」。
func TestRawEndpoint(t *testing.T) {
	r, db := newTestEngine(t)

	f := model.File{FilePath: "clip.mp4", FileName: "clip.mp4", FileType: "video/mp4"}
	mustCreate(t, db, &f)
	taskID := seedTask(t, db, f.FileID, aiSvc.TaskDone, 0, "")
	// 乱序落行，端点必须按 frame_index 回序。
	seedOutput(t, db, taskID, f.FileID, 2, "third")
	seedOutput(t, db, taskID, f.FileID, 0, "first")
	seedOutput(t, db, taskID, f.FileID, 1, "second")
	refineID := seedTask(t, db, f.FileID, aiSvc.TaskDone, taskID, aiSvc.RefineDone)
	noRawID := seedTask(t, db, f.FileID, aiSvc.TaskDone, 0, "")

	wantFrames := []struct {
		index float64
		text  string
	}{{0, "first"}, {1, "second"}, {2, "third"}}
	checkFrames := func(label string, out map[string]any) {
		items := listOf(out, "items")
		if len(items) != len(wantFrames) {
			t.Fatalf("%s: got %d items, want %d (%v)", label, len(items), len(wantFrames), out)
		}
		for i, raw := range items {
			m := mapOf(raw)
			if v, ok := m["frame_index"].(float64); !ok || uint(v) != uint(wantFrames[i].index) {
				t.Fatalf("%s item %d: frame_index = %#v, want %d", label, i, m["frame_index"], uint(wantFrames[i].index))
			}
			if m["raw_text"] != wantFrames[i].text {
				t.Fatalf("%s item %d: raw_text = %v, want %q", label, i, m["raw_text"], wantFrames[i].text)
			}
		}
	}

	code, out := doRequest(t, r, "GET", fmt.Sprintf("/api/ai/tasks/%d/raw", taskID), "")
	if code != 200 || out["ok"] != true || out["msg"] != "ok" {
		t.Fatalf("raw: got %d %v, want 200 ok=true msg=ok", code, out)
	}
	checkFrames("source task", out)

	// 重整理任务自己不存原文，GET 它必须拿到源的。
	code, out = doRequest(t, r, "GET", fmt.Sprintf("/api/ai/tasks/%d/raw", refineID), "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("refine raw: got %d %v, want 200 ok=true", code, out)
	}
	checkFrames("refine task", out)

	// 无原文任务：200 + 空数组，绝不能是 null。
	code, out = doRequest(t, r, "GET", fmt.Sprintf("/api/ai/tasks/%d/raw", noRawID), "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("empty raw: got %d %v, want 200 ok=true", code, out)
	}
	items, isList := out["items"].([]any)
	if !isList {
		t.Fatalf("empty items = %#v, want a non-nil array", out["items"])
	}
	if len(items) != 0 {
		t.Fatalf("empty items has %d entries, want 0", len(items))
	}

	// Unknown id → 404 NotFound; invalid id → 400 Bad Request.
	code, out = doRequest(t, r, "GET", "/api/ai/tasks/4242/raw", "")
	if msg, _ := out["msg"].(string); code != 404 || out["ok"] != false || msg == "" {
		t.Fatalf("unknown id: got %d %v, want 404 ok=false with non-empty msg", code, out)
	}
	code, out = doRequest(t, r, "GET", "/api/ai/tasks/abc/raw", "")
	if msg, _ := out["msg"].(string); code != 400 || out["ok"] != false || msg == "" {
		t.Fatalf("bad id: got %d %v, want 400 ok=false with non-empty msg", code, out)
	}
}

func seedSuggestionFile(t *testing.T, db *gorm.DB, path string) model.File {
	t.Helper()
	f := model.File{FilePath: path, FileName: filepath.Base(path), FileSize: 1, FileType: "image/jpeg"}
	mustCreate(t, db, &f)
	return f
}

func seedSuggestion(t *testing.T, db *gorm.DB, fileID, taskID uint, status, tag string) model.AISuggestion {
	t.Helper()
	s := model.AISuggestion{
		TaskID: taskID, FileID: fileID,
		CategoryName: "类型", TagName: tag,
		FinalCategoryName: "类型", FinalTagName: tag,
		ReviewStatus: status,
	}
	mustCreate(t, db, &s)
	return s
}

func TestListAISuggestionsGroupsByFile(t *testing.T) {
	r, db := newTestEngine(t)
	a := seedSuggestionFile(t, db, "dir/a.jpg")
	b := seedSuggestionFile(t, db, "dir/b.jpg")
	seedSuggestion(t, db, a.FileID, 1, "pending", "a1")
	seedSuggestion(t, db, a.FileID, 1, "approved", "skip")
	seedSuggestion(t, db, b.FileID, 1, "pending", "b1")
	seedSuggestion(t, db, b.FileID, 1, "pending", "b2")
	seedSuggestion(t, db, 999, 1, "pending", "ghost")

	code, out := doRequest(t, r, "GET", "/api/ai/suggestions", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	groups, ok := out["groups"].([]any)
	if !ok || len(groups) != 3 {
		t.Fatalf("groups = %v, want 3 entries", out["groups"])
	}
	first := groups[0].(map[string]any)
	if first["file_id"] != float64(a.FileID) || len(first["suggestions"].([]any)) != 1 {
		t.Fatalf("first group = %v, want file %d with 1 suggestion", first, a.FileID)
	}
	second := groups[1].(map[string]any)
	if second["file_path"] != "dir/b.jpg" || len(second["suggestions"].([]any)) != 2 {
		t.Fatalf("second group = %v, want dir/b.jpg with 2 suggestions", second)
	}
	ghost := groups[2].(map[string]any)
	if ghost["file_path"] != "" {
		t.Fatalf("ghost file_path = %q, want empty", ghost["file_path"])
	}
	pg := out["pagination"].(map[string]any)
	if pg["total"] != float64(4) {
		t.Fatalf("pagination = %v, want total 4", pg)
	}

	// 空页也必须是数组，前端才能稳定判断 groups.length。
	_, empty := doRequest(t, r, "GET", "/api/ai/suggestions?status=rejected", "")
	if groups, ok := empty["groups"].([]any); !ok || len(groups) != 0 {
		t.Fatalf("empty groups = %v, want []", empty["groups"])
	}
}

func TestListAISuggestionsFiltersByMatch(t *testing.T) {
	r, db := newTestEngine(t)
	matched := uint(10)
	c := seedSuggestionFile(t, db, "dir/c.jpg")
	d := seedSuggestionFile(t, db, "dir/d.jpg")
	e := seedSuggestionFile(t, db, "dir/e.jpg")
	mustCreate(t, db, &model.AISuggestion{
		TaskID: 1, FileID: c.FileID, CategoryName: "类型", TagName: "c1",
		FinalCategoryName: "类型", FinalTagName: "c1", MatchedTagID: &matched, ReviewStatus: "pending",
	})
	seedSuggestion(t, db, d.FileID, 1, "pending", "d1")
	mustCreate(t, db, &model.AISuggestion{
		TaskID: 1, FileID: e.FileID, CategoryName: "类型", TagName: "e1",
		FinalCategoryName: "类型", FinalTagName: "e1", MatchedTagID: &matched, ReviewStatus: "pending",
	})
	seedSuggestion(t, db, e.FileID, 1, "pending", "e2")

	assertGroups := func(query string, wantFiles []model.File, wantTotal float64) {
		t.Helper()
		code, out := doRequest(t, r, "GET", "/api/ai/suggestions?"+query, "")
		if code != 200 || out["ok"] != true {
			t.Fatalf("%s: got %d %v", query, code, out)
		}
		groups := out["groups"].([]any)
		if len(groups) != len(wantFiles) {
			t.Fatalf("%s: groups = %v, want %d files", query, groups, len(wantFiles))
		}
		for i, want := range wantFiles {
			got := groups[i].(map[string]any)
			if got["file_id"] != float64(want.FileID) {
				t.Fatalf("%s: group %d file_id = %v, want %d", query, i, got["file_id"], want.FileID)
			}
		}
		pg := out["pagination"].(map[string]any)
		if pg["total"] != wantTotal {
			t.Fatalf("%s: total = %v, want %v", query, pg["total"], wantTotal)
		}
	}

	assertGroups("match=reuse", []model.File{c, e}, 2)
	assertGroups("match=new", []model.File{d, e}, 2)
	assertGroups("match=all", []model.File{c, d, e}, 4)

	code, out := doRequest(t, r, "GET", "/api/ai/suggestions?match=bogus", "")
	if code != 400 || out["ok"] != false {
		t.Fatalf("invalid match: got %d %v, want 400 ok=false", code, out)
	}
}

func TestListAISuggestionsPagesBySuggestionBudget(t *testing.T) {
	r, db := newTestEngine(t)
	files := make([]model.File, 0, 11)
	for i := 1; i <= 11; i++ {
		f := seedSuggestionFile(t, db, fmt.Sprintf("dir/f%02d.jpg", i))
		seedSuggestion(t, db, f.FileID, 1, "pending", fmt.Sprintf("t%02d", i))
		files = append(files, f)
	}

	_, p1 := doRequest(t, r, "GET", "/api/ai/suggestions?page=1", "")
	groups1 := p1["groups"].([]any)
	pg1 := p1["pagination"].(map[string]any)
	if len(groups1) != 10 || pg1["total"] != float64(11) || pg1["total_pages"] != float64(2) || pg1["has_next"] != true {
		t.Fatalf("page 1 = %d groups, pagination %v; want 10 groups, total 11, 2 pages", len(groups1), pg1)
	}
	for i := 0; i < 10; i++ {
		g := groups1[i].(map[string]any)
		if g["file_id"] != float64(files[i].FileID) {
			t.Fatalf("page 1 group %d file_id = %v, want %d", i, g["file_id"], files[i].FileID)
		}
	}

	_, p2 := doRequest(t, r, "GET", "/api/ai/suggestions?page=2", "")
	groups2 := p2["groups"].([]any)
	pg2 := p2["pagination"].(map[string]any)
	if len(groups2) != 1 || pg2["has_prev"] != true {
		t.Fatalf("page 2 = %d groups, pagination %v; want 1 group with prev", len(groups2), pg2)
	}
	last := groups2[0].(map[string]any)
	if last["file_id"] != float64(files[10].FileID) {
		t.Fatalf("page 2 file_id = %v, want %d", last["file_id"], files[10].FileID)
	}
}

func TestListAISuggestionsKeepsFilesWhole(t *testing.T) {
	r, db := newTestEngine(t)
	files := make([]model.File, 0, 4)
	for _, tc := range []struct {
		path string
		n    int
	}{
		{"dir/a-six.jpg", 6},
		{"dir/b-six.jpg", 6},
		{"dir/c-twelve.jpg", 12},
		{"dir/d-one.jpg", 1},
	} {
		f := seedSuggestionFile(t, db, tc.path)
		for i := 0; i < tc.n; i++ {
			seedSuggestion(t, db, f.FileID, 1, "pending", fmt.Sprintf("s%02d", i))
		}
		files = append(files, f)
	}

	// 6 + 6 不能同页（12 > 10）；12 条的单文件独占一页，D 落到第 4 页。
	wantPerPage := []struct {
		file  model.File
		count int
	}{
		{files[0], 6},
		{files[1], 6},
		{files[2], 12},
		{files[3], 1},
	}
	for i, want := range wantPerPage {
		_, out := doRequest(t, r, "GET", fmt.Sprintf("/api/ai/suggestions?page=%d", i+1), "")
		groups := out["groups"].([]any)
		pg := out["pagination"].(map[string]any)
		if pg["total"] != float64(25) || pg["total_pages"] != float64(4) {
			t.Fatalf("page %d pagination = %v; want total 25, 4 pages", i+1, pg)
		}
		if len(groups) != 1 {
			t.Fatalf("page %d groups = %d, want 1 whole file", i+1, len(groups))
		}
		g := groups[0].(map[string]any)
		if g["file_id"] != float64(want.file.FileID) || len(g["suggestions"].([]any)) != want.count {
			t.Fatalf("page %d group = file %v with %d suggestions; want file %d with %d",
				i+1, g["file_id"], len(g["suggestions"].([]any)), want.file.FileID, want.count)
		}
	}

	// 越界页夹回最后一页，不返回空组。
	_, out := doRequest(t, r, "GET", "/api/ai/suggestions?page=99", "")
	pg := out["pagination"].(map[string]any)
	groups := out["groups"].([]any)
	if pg["page"] != float64(4) || len(groups) != 1 {
		t.Fatalf("clamped page = %v with %d groups; want page 4 with 1 group", pg["page"], len(groups))
	}
}

func TestPackSuggestionFiles(t *testing.T) {
	file := func(id uint, n int64) aiSvc.SuggestionFileSummary {
		return aiSvc.SuggestionFileSummary{FileID: id, Count: n}
	}
	for _, tc := range []struct {
		name  string
		files []aiSvc.SuggestionFileSummary
		want  [][]uint
	}{
		{
			name:  "files share a page while they fit",
			files: []aiSvc.SuggestionFileSummary{file(1, 3), file(2, 3), file(3, 3)},
			want:  [][]uint{{1, 2, 3}},
		},
		{
			name:  "next file moves whole to the next page",
			files: []aiSvc.SuggestionFileSummary{file(1, 6), file(2, 6), file(3, 5)},
			want:  [][]uint{{1}, {2}, {3}},
		},
		{
			name:  "oversized file gets its own page",
			files: []aiSvc.SuggestionFileSummary{file(1, 6), file(2, 12), file(3, 1)},
			want:  [][]uint{{1}, {2}, {3}},
		},
		{name: "empty", files: nil, want: [][]uint{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pages := aiSvc.PackSuggestionFiles(tc.files, 10)
			got := make([][]uint, 0, len(pages))
			for _, page := range pages {
				ids := make([]uint, 0, len(page))
				for _, f := range page {
					ids = append(ids, f.FileID)
				}
				got = append(got, ids)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("pages = %v, want %v", got, tc.want)
			}
		})
	}
}
