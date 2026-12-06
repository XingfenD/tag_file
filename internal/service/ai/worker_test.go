package ai_test

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/XingfenD/tag_file/internal/model"
	repoAI "github.com/XingfenD/tag_file/internal/repository/ai"
	"github.com/XingfenD/tag_file/internal/service/ai"
	"github.com/XingfenD/tag_file/internal/service/serr"
	"github.com/XingfenD/tag_file/pkg/imghash/imgtest"
	"github.com/XingfenD/tag_file/pkg/videoframe"
)

// The two seams of ports.go, faked: everything below drives the real pipeline
// against the real database, and only the frame extraction and the vision model
// are substitutes, so `go test` needs neither ffmpeg nor a running Ollama.
type fakeExtractor struct {
	dir    string // the owning test's t.TempDir(); the fake never owns or removes it
	frames [][]byte
	err    error
}

func (f fakeExtractor) Extract(ctx context.Context, p string, iv float64, mx int) (*videoframe.ExtractedFrames, error) {
	if f.err != nil {
		return nil, f.err
	}
	paths := make([]string, 0, len(f.frames))
	for i, frame := range f.frames {
		path := filepath.Join(f.dir, fmt.Sprintf("frame_%04d.jpg", i))
		if err := os.WriteFile(path, frame, 0o644); err != nil {
			return nil, err
		}
		paths = append(paths, path)
	}
	return videoframe.NewExtractedFrames(paths, ""), nil
}

// tagsPayload builds a valid answer with count entries in category 主体, tags
// named {prefix}{i} with value 值{i}.
func tagsPayload(prefix string, count int) string {
	var b strings.Builder
	b.WriteString(`{"tags":[`)
	for i := 0; i < count; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"category":"主体","tag":"%s%d","value":"值%d"}`, prefix, i, i)
	}
	b.WriteString("]}")
	return b.String()
}

// threeFrameVideo registers a video backed by a fakeExtractor of three distinct frames.
func threeFrameVideo(t *testing.T, svc *ai.Service) *model.File {
	t.Helper()
	svc.Extractor = fakeExtractor{dir: t.TempDir(), frames: [][]byte{
		imgtest.EncodeFrame(t, imgtest.TintRed, imgtest.BandBrightness(0b0000_1111)),
		imgtest.EncodeFrame(t, imgtest.TintBlue, imgtest.BandBrightness(0b1111_0000)),
		imgtest.EncodeFrame(t, imgtest.TintGreen, imgtest.BandBrightness(0b0011_0011)),
	}}
	return registerMedia(t, "v.mp4", []byte("dummy video content"))
}

// suggestionsJSON names one tag of the seeded library and one term of a category
// the library has never heard of, so a single batch walks both the matched path
// and the invented-category path.
const suggestionsJSON = `{"tags":[{"category":"主体","tag":"猫","value":"橘色"},{"category":"材质","tag":"皮革","value":""}]}`

// matchedJSON stays inside the seeded library, so the tests that use it produce no
// review-facing noise at all.
const matchedJSON = `{"tags":[{"category":"主体","tag":"猫","value":"橘色"}]}`

// workerFixture gives each test its own scan root, fresh database, and configured model
// name. The chdir is what makes the pipeline testable: File.FilePath is relative to the
// cwd, so the media the worker reads lives in a directory Go cleans up afterwards.
func workerFixture(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	setupTestDB(t)
	if err := newConfigSvc(t).Set(ai.KeyOllamaModel, "qwen2.5vl:7b"); err != nil {
		t.Fatalf("seed ollama_model: %v", err)
	}
}

// seedTagLibrary creates the library the model is shown and allowed to match against:
// one category with one tag. Anything else a suggestion names is a term the model
// invented, which is a review decision, not this pipeline's business.
func seedTagLibrary(t *testing.T) *model.Tag {
	t.Helper()
	if _, err := newCategorySvc(t).AddCategory("主体", ""); err != nil {
		t.Fatalf("add category: %v", err)
	}
	tag, err := newTagSvc(t).AddTag("主体", "猫", "", "")
	if err != nil {
		t.Fatalf("add tag: %v", err)
	}
	return tag
}

// registerMedia writes one file into the scan root and indexes it, which is the
// state both EnqueuePaths and processTask need: a row whose FilePath resolves to
// bytes on disk.
func registerMedia(t *testing.T, relPath string, content []byte) *model.File {
	t.Helper()
	if err := os.WriteFile(relPath, content, 0o644); err != nil {
		t.Fatalf("write %s: %v", relPath, err)
	}
	return seedFile(t, relPath)
}

// newestTask returns the highest-id task of one file; nil when it has none.
func newestTask(t *testing.T, fileID uint) *model.AITask {
	t.Helper()
	tasks := tasksOf(t, fileID)
	if len(tasks) == 0 {
		return nil
	}
	return &tasks[len(tasks)-1]
}

// statusOf is the polling variant of newestTask: it returns the latest task's
// status, or "" while the file has no task row yet.
func statusOf(t *testing.T, fileID uint) string {
	t.Helper()
	tasks := tasksOf(t, fileID)
	if len(tasks) == 0 {
		return ""
	}
	return tasks[len(tasks)-1].Status
}

// pendingOf loads the unreviewed suggestions of one file, oldest first.
func pendingOf(t *testing.T, fileID uint) []model.AISuggestion {
	t.Helper()
	items, _, err := repoAI.NewRepository(dbOf(t)).ListSuggestions().ByFileID(fileID).ByStatus(ai.ReviewPending).Exec()
	if err != nil {
		t.Fatalf("list suggestions: %v", err)
	}
	return items
}

// waitFor polls check every 50ms for at most 2s. The worker is asynchronous, so
// every assertion about what it produced goes through here instead of a fixed sleep.
func waitFor(t *testing.T, what string, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if check() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待超时(2s): %s", what)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// lineBuffer collects what the standard logger wrote during one test. The worker
// goroutine writes while the test goroutine reads, hence the mutex.
type lineBuffer struct {
	mu    sync.Mutex
	lines []string
}

func (b *lineBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lines = append(b.lines, strings.TrimRight(string(p), "\n"))
	return len(p), nil
}

// containing returns the recorded lines that hold substr.
func (b *lineBuffer) containing(substr string) []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	var hits []string
	for _, line := range b.lines {
		if strings.Contains(line, substr) {
			hits = append(hits, line)
		}
	}
	return hits
}

// captureLogs redirects the standard logger for the rest of one test: the worker logs
// the failures it writes into a task's Error column, and capturing them keeps `go test`
// output pristine while making the line assertable.
func captureLogs(t *testing.T) *lineBuffer {
	t.Helper()
	buf := &lineBuffer{}
	previous := log.Writer()
	log.SetOutput(buf)
	t.Cleanup(func() { log.SetOutput(previous) })
	return buf
}

// callWindow is one Recognize call: when it started, when it ended, and the prompt
// it was handed.
type callWindow struct {
	start  time.Time
	end    time.Time
	prompt string
}

func TestWorker_ProcessesQueuedTaskAndStoresPendingSuggestions(t *testing.T) {
	workerFixture(t)
	logs := captureLogs(t)
	matched := seedTagLibrary(t)

	frameRed := imgtest.EncodeFrame(t, imgtest.TintRed, imgtest.BandBrightness(0b0000_1111))
	frameBlue := imgtest.EncodeFrame(t, imgtest.TintBlue, imgtest.BandBrightness(0b1111_0000))

	svc := newAISvc(t)
	defer svc.StopWorker()
	// Three frames, two of them byte-identical: the task's frame count is what the
	// dedupe filter kept, so it proves both Extract and FilterSimilarFrames ran.
	svc.Extractor = fakeExtractor{dir: t.TempDir(), frames: [][]byte{frameRed, frameRed, frameBlue}}
	client := &scriptedClient{fallback: suggestionsJSON}
	svc.Client = client

	picture := registerMedia(t, "a.jpg", frameRed)
	movie := registerMedia(t, "b.mp4", []byte("dummy video content"))

	result, err := svc.EnqueuePaths([]string{"a.jpg", "b.mp4"}, false)
	if err != nil {
		t.Fatalf("EnqueuePaths: %v", err)
	}
	if len(result.Queued) != 2 {
		t.Fatalf("queued %d tasks, want 2 (skipped: %+v)", len(result.Queued), result.Skipped)
	}

	svc.StartWorker()
	waitFor(t, "图片与视频任务都变成 done", func() bool {
		return statusOf(t, picture.FileID) == ai.TaskDone && statusOf(t, movie.FileID) == ai.TaskDone
	})
	svc.StopWorker()

	// Per-frame recognition: one call for the picture, one call per surviving video frame.
	if got := client.callCount(); got != 3 {
		t.Errorf("模型被调用 %d 次, want 3 (图片 1 次 + 视频 2 帧各 1 次)", got)
	}
	// The picture is one frame read directly; the video goes through extract plus dedupe.
	if got := newestTask(t, picture.FileID).FrameCount; got != 1 {
		t.Errorf("图片任务 FrameCount = %d, want 1", got)
	}
	if got := newestTask(t, movie.FileID).FrameCount; got != 2 {
		t.Errorf("视频任务 FrameCount = %d, want 2 (抽 3 帧, 近似帧被过滤掉 1 帧)", got)
	}

	for _, file := range []*model.File{picture, movie} {
		suggestions := pendingOf(t, file.FileID)
		if len(suggestions) != 2 {
			t.Fatalf("%s 有 %d 条待审建议, want 2", file.FilePath, len(suggestions))
		}
		hit, invented := suggestions[0], suggestions[1]
		if hit.ReviewStatus != ai.ReviewPending || invented.ReviewStatus != ai.ReviewPending {
			t.Errorf("%s 建议状态 = %q/%q, want 全部 %q", file.FilePath, hit.ReviewStatus, invented.ReviewStatus, ai.ReviewPending)
		}
		// Before any review, the Final* columns carry exactly what the model wrote.
		for _, item := range suggestions {
			if item.FinalCategoryName != item.CategoryName || item.FinalTagName != item.TagName || item.FinalValue != item.TagValue {
				t.Errorf("建议 %s/%s 的 Final* 与原始值不一致: %s/%s(%q vs %q)",
					item.CategoryName, item.TagName, item.FinalCategoryName, item.FinalTagName, item.FinalValue, item.TagValue)
			}
			if item.FileID != file.FileID || item.TaskID != newestTask(t, file.FileID).TaskID {
				t.Errorf("建议 %s 的 TaskID/FileID = %d/%d, want %d/%d",
					item.TagName, item.TaskID, item.FileID, newestTask(t, file.FileID).TaskID, file.FileID)
			}
		}
		if hit.CategoryName != "主体" || hit.TagName != "猫" || hit.TagValue != "橘色" {
			t.Errorf("命中原库的建议被改写了: %+v", hit)
		}
		if hit.MatchedTagID == nil || *hit.MatchedTagID != matched.TagID {
			t.Errorf("「主体/猫」MatchedTagID = %v, want %d", derefAny(hit.MatchedTagID), matched.TagID)
		}
		// An invented category is stored verbatim: no category or tag is created,
		// just one pending new term.
		if invented.CategoryName != "材质" || invented.TagName != "皮革" || invented.TagValue != "" {
			t.Errorf("陌生分类的建议被改写了: %+v", invented)
		}
		if invented.MatchedTagID != nil {
			t.Errorf("「材质/皮革」不该匹配到标签: %d", *invented.MatchedTagID)
		}
	}

	// The unknown category must be named in the aggregate log line; wording and line
	// count are not a contract.
	if len(logs.containing("材质")) == 0 {
		t.Error("陌生分类的汇总日志缺失")
	}
}

func TestWorker_RecordsFailureAndAllowsRetry(t *testing.T) {
	workerFixture(t)
	logs := captureLogs(t)
	seedTagLibrary(t)

	svc := newAISvc(t)
	defer svc.StopWorker()
	// StopWorker before any StartWorker is a no-op, and must stay one: there is no
	// live run to stop, and the real shutdown below has to stop and wait for the pair
	// started later, or the test binary hangs.
	svc.StopWorker()
	client := &scriptedClient{fallbackErr: errors.New("模型不可达")}
	svc.Client = client
	svc.Extractor = fakeExtractor{}

	picture := registerMedia(t, "a.jpg", imgtest.EncodeFrame(t, imgtest.TintRed, imgtest.BandBrightness(0b0000_1111)))
	result, err := svc.EnqueuePaths([]string{"a.jpg"}, false)
	if err != nil {
		t.Fatalf("EnqueuePaths: %v", err)
	}
	failed := result.Queued[0]

	svc.StartWorker()
	waitFor(t, "图片任务变成 failed", func() bool { return statusOf(t, picture.FileID) == ai.TaskFailed })

	task := newestTask(t, picture.FileID)
	if task.TaskID != failed {
		t.Fatalf("失败的是任务 %d, want %d", task.TaskID, failed)
	}
	if !strings.Contains(task.Error, "模型不可达") {
		t.Errorf("Error = %q, want 含「模型不可达」", task.Error)
	}
	if got := countSuggestions(t, picture.FileID, ai.ReviewPending); got != 0 {
		t.Errorf("失败任务留下 %d 条待审建议, want 0 (不写半截)", got)
	}
	if len(logs.containing("模型不可达")) == 0 {
		t.Error("失败没有留下操作日志")
	}

	// An extraction failure leaves the reason and nothing else behind.
	movie := registerMedia(t, "b.mp4", []byte("dummy video content"))
	client.setFallback(matchedJSON, nil)
	svc.Extractor = fakeExtractor{err: errors.New("抽不出帧")}
	if _, err := svc.EnqueuePaths([]string{"b.mp4"}, false); err != nil {
		t.Fatalf("EnqueuePaths: %v", err)
	}
	waitFor(t, "视频任务变成 failed", func() bool { return statusOf(t, movie.FileID) == ai.TaskFailed })

	if movieTask := newestTask(t, movie.FileID); !strings.Contains(movieTask.Error, "抽不出帧") {
		t.Errorf("视频任务 Error = %q, want 含「抽不出帧」", movieTask.Error)
	}
	if got := countSuggestions(t, movie.FileID, ai.ReviewPending); got != 0 {
		t.Errorf("抽帧失败留下 %d 条待审建议, want 0", got)
	}
	if got := client.callCount(); got != 1 {
		t.Errorf("模型被调用 %d 次, want 1 (抽帧失败的任务不该问模型)", got)
	}

	// A retry is a new task row; failed history is never rewritten. The worker is
	// stopped first so the retry sits observably at queued, and stopping an
	// already-stopped run is a no-op (the deferred call below).
	svc.StopWorker()
	if err := svc.RetryTask(failed); err != nil {
		t.Fatalf("RetryTask: %v", err)
	}
	tasks := tasksOf(t, picture.FileID)
	if len(tasks) != 2 {
		t.Fatalf("重试后该文件有 %d 条任务, want 2", len(tasks))
	}
	if tasks[0].TaskID != failed || tasks[0].Status != ai.TaskFailed || !strings.Contains(tasks[0].Error, "模型不可达") {
		t.Errorf("旧任务被改写了: %+v", tasks[0])
	}
	if tasks[1].TaskID == failed || tasks[1].Status != ai.TaskQueued {
		t.Errorf("重试任务是 %+v, want 新行且 status=%q", tasks[1], ai.TaskQueued)
	}
	if got := countSuggestions(t, picture.FileID, ai.ReviewPending); got != 0 {
		t.Errorf("重试前该文件有 %d 条待审建议, want 0", got)
	}
}

func TestWorker_RestartMarksRunningFailedAndResumesQueued(t *testing.T) {
	workerFixture(t)
	seedTagLibrary(t)

	svc := newAISvc(t)
	defer svc.StopWorker()
	svc.Extractor = fakeExtractor{}
	client := &scriptedClient{fallback: matchedJSON}
	svc.Client = client

	// The state an interrupted process leaves behind: one row stuck at running, one never reached.
	interrupted := registerMedia(t, "old.jpg", imgtest.EncodeFrame(t, imgtest.TintRed, imgtest.BandBrightness(0b0000_1111)))
	resumed := registerMedia(t, "new.jpg", imgtest.EncodeFrame(t, imgtest.TintBlue, imgtest.BandBrightness(0b1111_0000)))
	stuck := seedTask(t, interrupted.FileID, ai.TaskRunning)
	queued := seedTask(t, resumed.FileID, ai.TaskQueued)

	svc.StartWorker()
	waitFor(t, "queued 任务被接着跑完", func() bool { return statusOf(t, resumed.FileID) == ai.TaskDone })

	if got := newestTask(t, resumed.FileID); got.TaskID != queued.TaskID {
		t.Errorf("处理掉的是任务 %d, want 入队那条 %d", got.TaskID, queued.TaskID)
	}
	svc.StopWorker()

	if got := client.callCount(); got != 1 {
		t.Errorf("模型被调用 %d 次, want 1 (被中断的任务不该重跑)", got)
	}
	if task := newestTask(t, interrupted.FileID); task.TaskID != stuck.TaskID || task.Status != ai.TaskFailed || task.Error == "" {
		t.Errorf("重启后旧 running 任务是 %+v, want failed 且带中断原因", task)
	}
	if got := pendingOf(t, resumed.FileID); len(got) != 1 || got[0].TagName != "猫" || got[0].FinalValue != "橘色" {
		t.Errorf("续跑任务的建议 = %+v, want 1 条「主体/猫=橘色」pending", got)
	}
}

func TestWorker_SequentialNotConcurrent(t *testing.T) {
	workerFixture(t)
	seedTagLibrary(t)

	const dwell = 20 * time.Millisecond

	svc := newAISvc(t)
	defer svc.StopWorker()
	svc.Extractor = fakeExtractor{}
	// The fourth call (index 3) is the one the shutdown phase parks inside
	// Recognize, so the first three run at their normal length.
	hold := make(chan struct{})
	releaseHold := sync.OnceFunc(func() { close(hold) })
	// Deferred here — not in a t.Cleanup, which runs only after the deferred StopWorker —
	// so LIFO order releases the parked Recognize before StopWorker joins the goroutine:
	// an assertion failing between the gate and its release fails fast instead of hanging.
	defer releaseHold()
	client := &scriptedClient{fallback: matchedJSON, dwell: dwell, hold: hold, holdFrom: 3}
	svc.Client = client

	files := make([]*model.File, 0, 3)
	paths := []string{"a.jpg", "b.jpg", "c.jpg"}
	for _, path := range paths {
		files = append(files, registerMedia(t, path, imgtest.EncodeFrame(t, imgtest.TintGreen, imgtest.BandBrightness(0b0011_0011))))
	}
	result, err := svc.EnqueuePaths(paths, false)
	if err != nil {
		t.Fatalf("EnqueuePaths: %v", err)
	}
	if len(result.Queued) != 3 {
		t.Fatalf("queued %d tasks, want 3 (skipped: %+v)", len(result.Queued), result.Skipped)
	}

	svc.StartWorker()
	waitFor(t, "3 个任务全部完成", func() bool {
		for _, file := range files {
			if statusOf(t, file.FileID) != ai.TaskDone {
				return false
			}
		}
		return true
	})

	calls := client.recordedWindows()
	if len(calls) != 3 {
		t.Fatalf("模型被调用 %d 次, want 3", len(calls))
	}
	// Non-overlapping call windows: only one recognition runs at a time, never two
	// competing for VRAM.
	for i := 1; i < len(calls); i++ {
		if calls[i].start.Before(calls[i-1].end) {
			t.Errorf("第 %d 次调用在第 %d 次结束前就开始了(%s → %s 撞上 %s → %s): 识别并发跑了",
				i+1, i, calls[i-1].start.Format("15:04:05.000"), calls[i-1].end.Format("15:04:05.000"),
				calls[i].start.Format("15:04:05.000"), calls[i].end.Format("15:04:05.000"))
		}
	}
	for i, call := range calls {
		if !strings.Contains(call.prompt, "主体") {
			t.Errorf("第 %d 次调用的提示词里没有标签库里的分类「主体」, 提示词构建没生效", i+1)
		}
	}

	// StopWorker must not return until the goroutine has really exited. The fourth call
	// is parked in Recognize and the worker blocks only on hold, so "not exited yet"
	// is deterministically observable here.
	last := registerMedia(t, "d.jpg", imgtest.EncodeFrame(t, imgtest.TintGray, imgtest.BandBrightness(0b1010_1010)))
	if _, err := svc.EnqueuePaths([]string{"d.jpg"}, false); err != nil {
		t.Fatalf("EnqueuePaths: %v", err)
	}
	waitFor(t, "第四个任务进到 Recognize 里", func() bool { return len(client.recordedWindows()) == 4 })

	stopped := make(chan struct{})
	go func() {
		svc.StopWorker()
		close(stopped)
	}()
	select {
	case <-stopped:
		t.Fatal("StopWorker 在识别还在进行的时候就返回了 (没有等 goroutine 退出)")
	case <-time.After(100 * time.Millisecond):
		// still running, which is the point.
	}

	// Release the in-flight task: it must run to completion, never be cut off
	// mid-recognition.
	releaseHold()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("放开在飞的任务后 StopWorker 仍没返回")
	}
	if got := newestTask(t, last.FileID); got.Status != ai.TaskDone {
		t.Errorf("关停时在飞的任务 %+v, want 跑完变成 done", got)
	}
	if got := countSuggestions(t, last.FileID, ai.ReviewPending); got != 1 {
		t.Errorf("在飞的任务留下 %d 条待审建议, want 1", got)
	}
}

func TestWorker_StopAtTaskBoundaryLeavesQueuedRows(t *testing.T) {
	workerFixture(t)
	seedTagLibrary(t)

	svc := newAISvc(t)
	defer svc.StopWorker()
	svc.Extractor = fakeExtractor{}

	frame := imgtest.EncodeFrame(t, imgtest.TintGreen, imgtest.BandBrightness(0b0011_0011))
	inFlight := registerMedia(t, "a.jpg", frame)
	waiting1 := registerMedia(t, "b.jpg", frame)
	waiting2 := registerMedia(t, "c.jpg", frame)
	paths := []string{"a.jpg", "b.jpg", "c.jpg"}
	result, err := svc.EnqueuePaths(paths, false)
	if err != nil {
		t.Fatalf("EnqueuePaths: %v", err)
	}
	if len(result.Queued) != 3 {
		t.Fatalf("queued %d tasks, want 3 (skipped: %+v)", len(result.Queued), result.Skipped)
	}

	// Every call parks on hold, so exactly one task can be in flight when the
	// shutdown starts and the other two stay claimable-but-unclaimed.
	hold := make(chan struct{})
	releaseHold := sync.OnceFunc(func() { close(hold) })
	defer releaseHold() // same fast-fail ordering as TestWorker_SequentialNotConcurrent
	client := &scriptedClient{fallback: matchedJSON, hold: hold, holdFrom: 0}
	svc.Client = client

	svc.StartWorker()
	waitFor(t, "第一个任务进到 Recognize 里", func() bool { return len(client.recordedWindows()) == 1 })

	stopped := make(chan struct{})
	go func() {
		svc.StopWorker()
		close(stopped)
	}()
	select {
	case <-stopped:
		t.Fatal("StopWorker 在在飞任务还卡在 Recognize 里的时候就返回了")
	case <-time.After(100 * time.Millisecond):
		// still running, which is the point.
	}

	releaseHold()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("放开在飞的任务后 StopWorker 仍没返回")
	}

	if got := newestTask(t, inFlight.FileID); got.Status != ai.TaskDone {
		t.Errorf("关停时在飞的任务 %+v, want 跑完变成 done", got)
	}
	// Shutdown stops only at a task boundary; remaining queued rows stay in the queue.
	for _, file := range []*model.File{waiting1, waiting2} {
		if got := newestTask(t, file.FileID); got.Status != ai.TaskQueued {
			t.Errorf("%s 的任务关停后变成 %q, want 仍是 %q (关停不该清空队列)", file.FilePath, got.Status, ai.TaskQueued)
		}
		if got := countSuggestions(t, file.FileID, ai.ReviewPending); got != 0 {
			t.Errorf("%s 的未认领任务留下 %d 条待审建议, want 0", file.FilePath, got)
		}
	}
	if got := len(client.recordedWindows()); got != 1 {
		t.Errorf("模型被调用 %d 次, want 1 (关停后不该再认领新任务)", got)
	}

	// Queued rows survive the stop; the next StartWorker resumes them.
	svc.StartWorker()
	waitFor(t, "重开后两条 queued 任务被接着跑完", func() bool {
		return statusOf(t, waiting1.FileID) == ai.TaskDone && statusOf(t, waiting2.FileID) == ai.TaskDone
	})
	svc.StopWorker()
	if got := len(client.recordedWindows()); got != 3 {
		t.Errorf("两轮总共调用 %d 次, want 3", got)
	}
}

// TestWorker_StartStopStart pins the per-run lifecycle: stop/done and the once-guard
// belong to one start→stop cycle, so the second StopWorker closes a channel its own
// StartWorker created. A second stop nobody closes would hang, hence the watchdog wait.
func TestWorker_StartStopStart(t *testing.T) {
	workerFixture(t)
	seedTagLibrary(t)

	svc := newAISvc(t)
	defer svc.StopWorker()
	svc.Extractor = fakeExtractor{}
	client := &scriptedClient{fallback: matchedJSON}
	svc.Client = client

	first := registerMedia(t, "a.jpg", imgtest.EncodeFrame(t, imgtest.TintRed, imgtest.BandBrightness(0b0000_1111)))
	if _, err := svc.EnqueuePaths([]string{"a.jpg"}, false); err != nil {
		t.Fatalf("EnqueuePaths: %v", err)
	}
	svc.StartWorker()
	waitFor(t, "第一轮任务变成 done", func() bool { return statusOf(t, first.FileID) == ai.TaskDone })
	svc.StopWorker()
	if got := client.callCount(); got != 1 {
		t.Fatalf("第一轮模型被调用 %d 次, want 1", got)
	}

	// Round two on the same Service: the new worker consumes newly queued rows and
	// the fresh stop/done pair really stops.
	second := registerMedia(t, "b.jpg", imgtest.EncodeFrame(t, imgtest.TintBlue, imgtest.BandBrightness(0b1111_0000)))
	if _, err := svc.EnqueuePaths([]string{"b.jpg"}, false); err != nil {
		t.Fatalf("EnqueuePaths: %v", err)
	}
	svc.StartWorker()
	waitFor(t, "第二轮任务变成 done", func() bool { return statusOf(t, second.FileID) == ai.TaskDone })

	stopped := make(chan struct{})
	go func() {
		svc.StopWorker()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("第二次 StopWorker 没有返回: start→stop→start 在同一 Service 上卡死了")
	}

	if got := client.callCount(); got != 2 {
		t.Errorf("两轮总共调用 %d 次, want 2", got)
	}
	for _, file := range []*model.File{first, second} {
		if got := newestTask(t, file.FileID); got.Status != ai.TaskDone {
			t.Errorf("%s 的任务 %+v, want done", file.FilePath, got)
		}
		if got := pendingOf(t, file.FileID); len(got) != 1 {
			t.Errorf("%s 有 %d 条待审建议, want 1", file.FilePath, len(got))
		}
	}
	// Stopping an already-stopped run stays a harmless no-op (idempotent).
	svc.StopWorker()
}

// TestWorker_RebuildsClientFromSettingsPerTask pins the production path where a nil
// svc.Client makes recognize build a client from the current Settings() per task. The
// failure's address is the evidence: it names the port configured now, never the old one.
func TestWorker_RebuildsClientFromSettingsPerTask(t *testing.T) {
	workerFixture(t)
	captureLogs(t)
	seedTagLibrary(t)

	svc := newAISvc(t)
	defer svc.StopWorker()
	svc.Extractor = fakeExtractor{}

	config := newConfigSvc(t)
	oldPort := closedLocalPort(t)
	if err := config.Set(ai.KeyOllamaURL, "http://127.0.0.1:"+oldPort); err != nil {
		t.Fatalf("set ollama_url: %v", err)
	}

	picture := registerMedia(t, "a.jpg", imgtest.EncodeFrame(t, imgtest.TintRed, imgtest.BandBrightness(0b0000_1111)))
	result, err := svc.EnqueuePaths([]string{"a.jpg"}, false)
	if err != nil {
		t.Fatalf("EnqueuePaths: %v", err)
	}
	if len(result.Queued) != 1 {
		t.Fatalf("queued %d tasks, want 1 (skipped: %+v)", len(result.Queued), result.Skipped)
	}
	svc.StartWorker()
	waitFor(t, "指向第一个死地址的任务变成 failed", func() bool { return statusOf(t, picture.FileID) == ai.TaskFailed })
	svc.StopWorker()

	task := newestTask(t, picture.FileID)
	if !strings.Contains(task.Error, oldPort) || !strings.Contains(task.Error, "connection refused") {
		t.Errorf("Error = %q, want 点名 127.0.0.1:%s 的 connection refused", task.Error, oldPort)
	}

	newPort := closedLocalPort(t)
	if newPort == oldPort {
		t.Fatalf("两次保留到同一个端口 %s, 无法区分配置是否被重读", newPort)
	}
	if err := config.Set(ai.KeyOllamaURL, "http://127.0.0.1:"+newPort); err != nil {
		t.Fatalf("set ollama_url: %v", err)
	}
	// The edit lands while no worker runs; the retried task must speak the new
	// address because the client is built per task, not at NewService.
	if err := svc.RetryTask(result.Queued[0]); err != nil {
		t.Fatalf("RetryTask: %v", err)
	}
	svc.StartWorker()
	waitFor(t, "重试任务在另一个死地址上失败", func() bool { return statusOf(t, picture.FileID) == ai.TaskFailed })
	svc.StopWorker()

	retried := newestTask(t, picture.FileID)
	if retried.TaskID == task.TaskID {
		t.Fatalf("重试没有产生新任务行: %+v", retried)
	}
	if !strings.Contains(retried.Error, newPort) {
		t.Errorf("重试任务 Error = %q, want 点名新地址端口 %s", retried.Error, newPort)
	}
	if strings.Contains(retried.Error, oldPort) {
		t.Errorf("重试任务还在报旧地址 %s: 客户端没有按当前配置重建: %q", oldPort, retried.Error)
	}
	if got := countSuggestions(t, picture.FileID, ai.ReviewPending); got != 0 {
		t.Errorf("两个失败任务留下 %d 条待审建议, want 0", got)
	}
}

// TestWorker_OversizedSuggestionSetIsTruncatedAndReported pins that an oversized answer
// lands as exactly one batch, truncated to maxTaskSuggestions in model order and reported
// in Error — never a second non-transactional insert, never a silent drop.
func TestWorker_OversizedSuggestionSetIsTruncatedAndReported(t *testing.T) {
	workerFixture(t)
	captureLogs(t)
	seedTagLibrary(t)

	// 60 valid entries inside the seeded category: above the 50-row cap, yet below the
	// repository's 100-row batch boundary, so one batch must cover everything kept.
	payload := tagsPayload("标签", 60)

	svc := newAISvc(t)
	defer svc.StopWorker()
	svc.Extractor = fakeExtractor{}
	client := &scriptedClient{fallback: payload}
	svc.Client = client

	picture := registerMedia(t, "a.jpg", imgtest.EncodeFrame(t, imgtest.TintRed, imgtest.BandBrightness(0b0000_1111)))
	if _, err := svc.EnqueuePaths([]string{"a.jpg"}, false); err != nil {
		t.Fatalf("EnqueuePaths: %v", err)
	}
	svc.StartWorker()
	waitFor(t, "超长答案的任务变成 done", func() bool { return statusOf(t, picture.FileID) == ai.TaskDone })
	svc.StopWorker()

	// 50 is a literal here on purpose: it pins that the persisted set stays
	// below the repository's 100-row batch boundary. Changing
	// maxTaskSuggestions must be a deliberate decision that updates this test.
	suggestions := pendingOf(t, picture.FileID)
	if len(suggestions) != 50 {
		t.Fatalf("待审建议 %d 条, want 恰好 50 (截断到上限, 绝不出现第二批量)", len(suggestions))
	}
	if suggestions[0].TagName != "标签0" || suggestions[49].TagName != "标签49" {
		t.Errorf("留下的不是模型顺序的前 50 条: 首=%q 尾=%q", suggestions[0].TagName, suggestions[49].TagName)
	}
	if got := client.callCount(); got != 1 {
		t.Errorf("模型被调用 %d 次, want 1", got)
	}
}

// TestWorker_PerFrameCallsOneImageEach pins the shape of per-frame recognition: each kept
// frame gets exactly one Recognize carrying exactly one image, FrameCount counts every fed
// frame, and identical answers fold into one review row through mergeRawTags.
func TestWorker_PerFrameCallsOneImageEach(t *testing.T) {
	workerFixture(t)
	captureLogs(t)
	seedTagLibrary(t)

	svc := newAISvc(t)
	defer svc.StopWorker()
	movie := threeFrameVideo(t, svc)
	client := &scriptedClient{fallback: matchedJSON}
	svc.Client = client

	if _, err := svc.EnqueuePaths([]string{"v.mp4"}, false); err != nil {
		t.Fatalf("EnqueuePaths: %v", err)
	}
	svc.StartWorker()
	waitFor(t, "三帧任务变成 done", func() bool { return statusOf(t, movie.FileID) == ai.TaskDone })
	svc.StopWorker()

	if got := client.callCount(); got != 3 {
		t.Errorf("模型被调用 %d 次, want 3 (三帧各一次)", got)
	}
	// Direct evidence of per-frame feeding: every call receives exactly one image.
	counts := client.recordedImageCounts()
	if len(counts) != 3 {
		t.Fatalf("记录了 %d 次调用的图片数, want 3", len(counts))
	}
	for i, n := range counts {
		if n != 1 {
			t.Errorf("第 %d 次调用收到 %d 张图, want 1 (一次只喂一帧)", i+1, n)
		}
	}
	if got := newestTask(t, movie.FileID).FrameCount; got != 3 {
		t.Errorf("FrameCount = %d, want 3", got)
	}
	if got := pendingOf(t, movie.FileID); len(got) != 1 {
		t.Errorf("待审建议 %d 条, want 1 (三帧同答案合并去重)", len(got))
	}
}

// TestWorker_BadFrameIsolated pins partial-failure semantics: one broken frame — a client
// error or an unparsable answer, same shape — must not fail the task. The run continues,
// surviving frames reach review, the task lands on done, and Error names the lost frame.
func TestWorker_BadFrameIsolated(t *testing.T) {
	for _, tc := range []struct {
		name   string
		script func() *scriptedClient
	}{
		{"client error", func() *scriptedClient {
			return &scriptedClient{fallback: matchedJSON, errs: map[int]error{2: errors.New("模型抽风")}}
		}},
		{"bad json", func() *scriptedClient {
			return &scriptedClient{fallback: matchedJSON, outs: map[int]string{2: "这不是 JSON"}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workerFixture(t)
			captureLogs(t)
			seedTagLibrary(t)

			svc := newAISvc(t)
			defer svc.StopWorker()
			movie := threeFrameVideo(t, svc)
			client := tc.script()
			svc.Client = client

			if _, err := svc.EnqueuePaths([]string{"v.mp4"}, false); err != nil {
				t.Fatalf("EnqueuePaths: %v", err)
			}
			svc.StartWorker()
			waitFor(t, "坏一帧的视频任务变成 done", func() bool { return statusOf(t, movie.FileID) == ai.TaskDone })
			svc.StopWorker()

			// Frames after the bad one keep running: all three calls must happen.
			if got := client.callCount(); got != 3 {
				t.Errorf("模型被调用 %d 次, want 3 (失败帧不截断后续帧)", got)
			}
			if got := pendingOf(t, movie.FileID); len(got) != 1 {
				t.Errorf("待审建议 %d 条, want 1 (好帧的答案照常入库)", len(got))
			}
			task := newestTask(t, movie.FileID)
			// The note must name the failed frame (2) and the failure ratio; the
			// phrasing is not a contract.
			for _, want := range []string{"2", "1/3"} {
				if !strings.Contains(task.Error, want) {
					t.Errorf("Error = %q, want 含 %q", task.Error, want)
				}
			}
		})
	}
}

// TestWorker_AllFramesFail pins the all-failed case: with no frame surviving there is
// nothing to persist, so the task fails with the pinned summary that wraps (not flattens)
// the first reason.
func TestWorker_AllFramesFail(t *testing.T) {
	workerFixture(t)
	captureLogs(t)
	seedTagLibrary(t)

	svc := newAISvc(t)
	defer svc.StopWorker()
	movie := threeFrameVideo(t, svc)
	svc.Client = &scriptedClient{fallbackErr: errors.New("模型不可达")}

	if _, err := svc.EnqueuePaths([]string{"v.mp4"}, false); err != nil {
		t.Fatalf("EnqueuePaths: %v", err)
	}
	svc.StartWorker()
	waitFor(t, "全帧失败的任务变成 failed", func() bool { return statusOf(t, movie.FileID) == ai.TaskFailed })
	svc.StopWorker()

	task := newestTask(t, movie.FileID)
	// The note must carry the frame count (3) and the first reason; the phrasing is
	// not a contract.
	for _, want := range []string{"3", "模型不可达"} {
		if !strings.Contains(task.Error, want) {
			t.Errorf("Error = %q, want 含 %q", task.Error, want)
		}
	}
	if got := countSuggestions(t, movie.FileID, ai.ReviewPending); got != 0 {
		t.Errorf("全败任务留下 %d 条待审建议, want 0 (不写半截)", got)
	}
}

// TestWorker_MergedSetTruncatedAfterDedupe pins the order of the pipeline's last two
// folds: merge first, cap second. Two frames of 40 distinct tags merge to 80, so the cap
// writes 50 and the note reports 80/30 — impossible if the cap were applied per frame.
func TestWorker_MergedSetTruncatedAfterDedupe(t *testing.T) {
	workerFixture(t)
	captureLogs(t)
	seedTagLibrary(t)

	svc := newAISvc(t)
	defer svc.StopWorker()
	// Not threeFrameVideo: this test pins two frames of 40 tags each, so the frame
	// count must not be fixed at three by the helper.
	svc.Extractor = fakeExtractor{dir: t.TempDir(), frames: [][]byte{
		imgtest.EncodeFrame(t, imgtest.TintRed, imgtest.BandBrightness(0b0000_1111)),
		imgtest.EncodeFrame(t, imgtest.TintBlue, imgtest.BandBrightness(0b1111_0000)),
	}}
	movie := registerMedia(t, "v.mp4", []byte("dummy video content"))
	client := &scriptedClient{outs: map[int]string{1: tagsPayload("A", 40), 2: tagsPayload("B", 40)}}
	svc.Client = client

	if _, err := svc.EnqueuePaths([]string{"v.mp4"}, false); err != nil {
		t.Fatalf("EnqueuePaths: %v", err)
	}
	svc.StartWorker()
	waitFor(t, "合并后超上限的任务变成 done", func() bool { return statusOf(t, movie.FileID) == ai.TaskDone })
	svc.StopWorker()

	if got := pendingOf(t, movie.FileID); len(got) != 50 {
		t.Fatalf("待审建议 %d 条, want 恰好 50 (合并去重后才截断)", len(got))
	}
	task := newestTask(t, movie.FileID)
	if !strings.Contains(task.Error, "80") || !strings.Contains(task.Error, "30") {
		t.Errorf("截断未按合并后的 80/30 报告: Error = %q", task.Error)
	}
}

// The invariant the whole feature stands on: a completed recognition never touches the tag
// library or the file's own tags — every proposal waits in the review queue until a human
// approves it. Without this check, stray writes at suggestion time stay invisible.
func TestWorker_RecognitionCreatesNoTagAndTagsNoFile(t *testing.T) {
	workerFixture(t)
	captureLogs(t)
	seedTagLibrary(t)

	before := tagNames(t)
	categoriesBefore := categoryNames(t)

	svc := newAISvc(t)
	defer svc.StopWorker()
	svc.Extractor = fakeExtractor{}
	// suggestionsJSON names 主体/猫 (in the library) and 材质/皮革 (invented): the two
	// ways a stray write could appear — reusing a real tag, or creating a new one.
	svc.Client = &scriptedClient{fallback: suggestionsJSON}

	picture := registerMedia(t, "a.jpg", imgtest.EncodeFrame(t, imgtest.TintRed, imgtest.BandBrightness(0b0000_1111)))
	if _, err := svc.EnqueuePaths([]string{"a.jpg"}, false); err != nil {
		t.Fatalf("EnqueuePaths: %v", err)
	}
	svc.StartWorker()
	waitFor(t, "任务变成 done", func() bool { return statusOf(t, picture.FileID) == ai.TaskDone })
	svc.StopWorker()

	if got := countSuggestions(t, picture.FileID, ai.ReviewPending); got != 2 {
		t.Fatalf("待审建议 %d 条, want 2 (识别本身要真的产出, 否则后面的断言是空的)", got)
	}
	if got := tagNames(t); !equalNames(before, got) {
		t.Errorf("标签库被识别改写了: 之前 %v, 之后 %v", before, got)
	}
	if got := categoryNames(t); !equalNames(categoriesBefore, got) {
		t.Errorf("分类列表被识别改写了: 之前 %v, 之后 %v", categoriesBefore, got)
	}

	file, err := newFileSvc(t).FindByID(picture.FileID)
	if err != nil {
		t.Fatalf("find file: %v", err)
	}
	if file.TagCnt != 0 {
		t.Errorf("File.TagCnt = %d, want 0 (识别不该动这个计数器)", file.TagCnt)
	}
	groups, err := newFileSvc(t).ListGroups(file.FilePath)
	if err != nil {
		t.Fatalf("list groups: %v", err)
	}
	if len(groups) != 0 {
		t.Errorf("识别建了 %d 个标签组, want 0", len(groups))
	}
	if assoc := fileTagState(t, file.FilePath, picture.FileID); len(assoc) != 0 {
		t.Errorf("文件 %s 被识别打上了 %d 个标签, want 0: %+v", file.FilePath, len(assoc), assoc)
	}
}

// tagNames and categoryNames snapshot the two library tables by name, so a test can
// diff them across a run.
func tagNames(t *testing.T) []string {
	t.Helper()
	tags, _, err := newTagSvc(t).ListTags("", 0, 0)
	if err != nil {
		t.Fatalf("list tags: %v", err)
	}
	names := make([]string, 0, len(tags))
	for _, tag := range tags {
		names = append(names, tag.TagName)
	}
	return names
}

func categoryNames(t *testing.T) []string {
	t.Helper()
	categories, _, err := newCategorySvc(t).ListCategories(0, 0)
	if err != nil {
		t.Fatalf("list categories: %v", err)
	}
	names := make([]string, 0, len(categories))
	for _, category := range categories {
		names = append(names, category.CategoryName)
	}
	return names
}

func equalNames(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := make(map[string]int, len(a))
	for _, name := range a {
		seen[name]++
	}
	for _, name := range b {
		seen[name]--
		if seen[name] < 0 {
			return false
		}
	}
	return true
}

// A panic inside one recognition must neither leave its row at "running" nor take the
// process down — this feature runs inside the WebUI. The row lands on the same terminal
// failure an ordinary error produces, and the next queued file is still recognised.
func TestWorker_PanicFailsTaskAndKeepsWorkerAlive(t *testing.T) {
	workerFixture(t)
	captureLogs(t)
	seedTagLibrary(t)

	svc := newAISvc(t)
	defer svc.StopWorker()
	svc.Extractor = fakeExtractor{}
	svc.Client = &scriptedClient{fallback: matchedJSON, panics: map[int]bool{1: true}}

	broken := registerMedia(t, "a.jpg", imgtest.EncodeFrame(t, imgtest.TintRed, imgtest.BandBrightness(0b0000_1111)))
	next := registerMedia(t, "b.jpg", imgtest.EncodeFrame(t, imgtest.TintBlue, imgtest.BandBrightness(0b1111_0000)))
	if _, err := svc.EnqueuePaths([]string{"a.jpg", "b.jpg"}, false); err != nil {
		t.Fatalf("EnqueuePaths: %v", err)
	}

	svc.StartWorker()
	// Both halves in one wait: the panicking task reached a terminal state, and the
	// worker survived it far enough to finish the file behind it.
	waitFor(t, "panic 任务失败且下一个任务照常完成", func() bool {
		return statusOf(t, broken.FileID) == ai.TaskFailed && statusOf(t, next.FileID) == ai.TaskDone
	})
	svc.StopWorker()

	task := newestTask(t, broken.FileID)
	if !strings.Contains(task.Error, "故意炸一下") {
		t.Errorf("panic 任务的 Error = %q, want 写明 panic 及其值", task.Error)
	}
	if got := countSuggestions(t, broken.FileID, ai.ReviewPending); got != 0 {
		t.Errorf("panic 任务留下 %d 条待审建议, want 0", got)
	}
	if got := countSuggestions(t, next.FileID, ai.ReviewPending); got != 1 {
		t.Errorf("后继任务有 %d 条待审建议, want 1 (worker 没被 panic 拖死)", got)
	}
}

// A "running" row nobody in this process is executing — a previous process's, or one
// whose failure write failed — is never claimed again, so RetryTask is its only recovery.
func TestRetryTask_RestartsStaleRunningTask(t *testing.T) {
	workerFixture(t)
	captureLogs(t)
	seedTagLibrary(t)

	stalled := registerMedia(t, "a.jpg", imgtest.EncodeFrame(t, imgtest.TintRed, imgtest.BandBrightness(0b0000_1111)))
	queuedFile := registerMedia(t, "b.jpg", imgtest.EncodeFrame(t, imgtest.TintBlue, imgtest.BandBrightness(0b1111_0000)))
	stuck := seedTask(t, stalled.FileID, ai.TaskRunning)
	queued := seedTask(t, queuedFile.FileID, ai.TaskQueued)
	seedSuggestions(t, stuck.TaskID, stalled.FileID, ai.ReviewPending, 2)

	// No StartWorker: nothing owns the running row, which is exactly the state a
	// restart sweep did not reach (a long-lived process, or a failed failure write).
	svc := newAISvc(t)
	if err := svc.RetryTask(stuck.TaskID); err != nil {
		t.Fatalf("重试中断的 running 任务: %v", err)
	}

	tasks := tasksOf(t, stalled.FileID)
	if len(tasks) != 2 {
		t.Fatalf("重试后该文件有 %d 条任务, want 2", len(tasks))
	}
	if tasks[0].TaskID != stuck.TaskID || tasks[0].Status != ai.TaskRunning {
		t.Errorf("旧行被改写了: %+v, want 原样保留 status=%q", tasks[0], ai.TaskRunning)
	}
	if tasks[1].Status != ai.TaskQueued {
		t.Errorf("重试任务是 %+v, want 新的 queued 行", tasks[1])
	}
	if got := countSuggestions(t, stalled.FileID, ai.ReviewPending); got != 0 {
		t.Errorf("重试后残留 %d 条待审建议, want 0", got)
	}

	// queued is not stalled, it is waiting its turn; done is finished. Neither is
	// retryable, so RetryTask cannot rewrite rows that are not actually stalled.
	if err := svc.RetryTask(queued.TaskID); err == nil {
		t.Error("重试 queued 任务竟然成功了")
	} else if !errors.Is(err, serr.Conflict) {
		t.Errorf("queued 任务的重试错误 = %v, want serr.Conflict", err)
	}
}

// The guard that makes recovery safe: a row the worker is inside right now keeps its
// suggestions and its single model run, so RetryTask refuses it.
func TestRetryTask_RefusesLiveRunningTask(t *testing.T) {
	workerFixture(t)
	captureLogs(t)
	seedTagLibrary(t)

	svc := newAISvc(t)
	defer svc.StopWorker()
	svc.Extractor = fakeExtractor{}
	hold := make(chan struct{})
	release := sync.OnceFunc(func() { close(hold) })
	defer release()
	// The first call is the one parked inside Recognize, which is how the test gets a
	// task provably in flight at the moment it retries it: scriptedClient records its
	// window on entry, so a recorded call means the recognition is under way.
	client := &scriptedClient{fallback: matchedJSON, hold: hold, holdFrom: 0}
	svc.Client = client

	picture := registerMedia(t, "a.jpg", imgtest.EncodeFrame(t, imgtest.TintRed, imgtest.BandBrightness(0b0000_1111)))
	if _, err := svc.EnqueuePaths([]string{"a.jpg"}, false); err != nil {
		t.Fatalf("EnqueuePaths: %v", err)
	}
	svc.StartWorker()
	waitFor(t, "任务进到识别里", func() bool { return len(client.recordedWindows()) == 1 })

	task := newestTask(t, picture.FileID)
	if task.Status != ai.TaskRunning {
		t.Fatalf("在飞任务 status = %q, want %q", task.Status, ai.TaskRunning)
	}
	err := svc.RetryTask(task.TaskID)
	if err == nil {
		t.Fatal("重试一个正在执行的任务竟然成功了")
	}
	if !errors.Is(err, serr.Conflict) {
		t.Errorf("重试错误 = %v, want serr.Conflict", err)
	}
	if got := tasksOf(t, picture.FileID); len(got) != 1 {
		t.Errorf("任务数 = %d, want 1 (拒绝在飞任务不该另起一行)", len(got))
	}

	release()
	waitFor(t, "在飞任务自己跑完", func() bool { return statusOf(t, picture.FileID) == ai.TaskDone })
	svc.StopWorker()
	if got := countSuggestions(t, picture.FileID, ai.ReviewPending); got != 1 {
		t.Errorf("在飞任务的建议 = %d 条, want 1 (没被重试删掉)", got)
	}
}

// closedLocalPort reserves a loopback TCP port and closes the listener again,
// handing back a 127.0.0.1 address with provably nothing behind it: dialing it
// fails immediately with "connection refused", no external network involved.
func closedLocalPort(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve loopback port: %v", err)
	}
	port := fmt.Sprint(listener.Addr().(*net.TCPAddr).Port)
	if err := listener.Close(); err != nil {
		t.Fatalf("close listener: %v", err)
	}
	return port
}

// derefAny prints a matched tag pointer for a readable failure message.
func derefAny(id *uint) any {
	if id == nil {
		return nil
	}
	return *id
}

// TestWorker_EmptyModelConfigFailsPerProvider checks each provider in turn: the missing
// model name is the current endpoint's (the fixture's ollama_model cannot cover openai or
// anthropic) and must stop the task before any client — hence the fake seam — is built.
func TestWorker_EmptyModelConfigFailsPerProvider(t *testing.T) {
	for _, tc := range []struct{ provider, label string }{
		{ai.ProviderOllama, "Ollama"},
		{ai.ProviderOpenAI, "OpenAI"},
		{ai.ProviderAnthropic, "Anthropic"},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			workerFixture(t)
			logs := captureLogs(t)
			seedTagLibrary(t)
			if err := newConfigSvc(t).Set(ai.KeyProvider, tc.provider); err != nil {
				t.Fatalf("set ai_provider: %v", err)
			}
			if tc.provider == ai.ProviderOllama {
				// The fixture seeded the vision model name, so it must be cleared
				// explicitly — what the config page can do.
				if err := newConfigSvc(t).Set(ai.KeyOllamaModel, ""); err != nil {
					t.Fatalf("clear ollama_model: %v", err)
				}
			}
			// The other providers default to an empty (unconfigured) model name already.

			svc := newAISvc(t)
			defer svc.StopWorker()
			svc.Extractor = fakeExtractor{}
			client := &scriptedClient{fallback: matchedJSON}
			svc.Client = client

			picture := registerMedia(t, "a.jpg", imgtest.EncodeFrame(t, imgtest.TintRed, imgtest.BandBrightness(0b0000_1111)))
			if _, err := svc.EnqueuePaths([]string{"a.jpg"}, false); err != nil {
				t.Fatalf("EnqueuePaths: %v", err)
			}
			svc.StartWorker()
			waitFor(t, "缺模型名的任务变成 failed", func() bool { return statusOf(t, picture.FileID) == ai.TaskFailed })

			task := newestTask(t, picture.FileID)
			// The error must name the provider whose model is missing; the rest of the
			// wording is not a contract.
			if !strings.Contains(task.Error, tc.label) {
				t.Errorf("Error = %q, want 点名 %s 端点", task.Error, tc.label)
			}
			if got := countSuggestions(t, picture.FileID, ai.ReviewPending); got != 0 {
				t.Errorf("失败任务留下 %d 条待审建议, want 0", got)
			}
			svc.StopWorker()
			if got := client.callCount(); got != 0 {
				t.Errorf("模型被调用 %d 次, want 0 (配置缺失要在建客户端之前就拦下)", got)
			}
			if len(logs.containing(tc.label)) == 0 {
				t.Errorf("缺配置没有留下 %s 的操作日志", tc.label)
			}
		})
	}
}

// TestWorker_ProviderDispatchFollowsConfig pins dispatch and per-task rebuild in one run:
// every leg edits config while no worker runs, retries the same file, and the failure names
// the port the config now selects (garbage ai_provider falls back to the ollama URL).
func TestWorker_ProviderDispatchFollowsConfig(t *testing.T) {
	workerFixture(t)
	seedTagLibrary(t)

	svc := newAISvc(t)
	defer svc.StopWorker()
	svc.Extractor = fakeExtractor{}
	config := newConfigSvc(t)
	set := func(key, value string) {
		t.Helper()
		if err := config.Set(key, value); err != nil {
			t.Fatalf("set %s: %v", key, err)
		}
	}

	picture := registerMedia(t, "a.jpg", imgtest.EncodeFrame(t, imgtest.TintRed, imgtest.BandBrightness(0b0000_1111)))
	result, err := svc.EnqueuePaths([]string{"a.jpg"}, false)
	if err != nil {
		t.Fatalf("EnqueuePaths: %v", err)
	}
	if len(result.Queued) != 1 {
		t.Fatalf("queued %d tasks, want 1 (skipped: %+v)", len(result.Queued), result.Skipped)
	}

	failOnce := func(why string) *model.AITask {
		t.Helper()
		svc.StartWorker()
		waitFor(t, why, func() bool { return statusOf(t, picture.FileID) == ai.TaskFailed })
		svc.StopWorker()
		return newestTask(t, picture.FileID)
	}
	retry := func() {
		t.Helper()
		if err := svc.RetryTask(result.Queued[0]); err != nil {
			t.Fatalf("RetryTask: %v", err)
		}
	}

	ollamaPort := closedLocalPort(t)
	openaiPort := closedLocalPort(t)
	anthropicPort := closedLocalPort(t)
	if ollamaPort == openaiPort || openaiPort == anthropicPort || ollamaPort == anthropicPort {
		t.Fatalf("保留到重复端口 (%s/%s/%s), 无法区分端点", ollamaPort, openaiPort, anthropicPort)
	}

	set(ai.KeyOllamaURL, "http://127.0.0.1:"+ollamaPort)
	task := failOnce("默认 ollama 端点在死地址上失败")
	if !strings.Contains(task.Error, ollamaPort) {
		t.Errorf("Error = %q, want 点名 ollama 端口 %s", task.Error, ollamaPort)
	}

	set(ai.KeyProvider, ai.ProviderOpenAI)
	set(ai.KeyOpenAIURL, "http://127.0.0.1:"+openaiPort)
	set(ai.KeyOpenAIModel, "gpt-4o")
	retry()
	task = failOnce("切到 openai 后在另一个死地址上失败")
	if !strings.Contains(task.Error, openaiPort) || strings.Contains(task.Error, ollamaPort) {
		t.Errorf("Error = %q, want 只点名 openai 端口 %s (分派没有跟着 ai_provider 走)", task.Error, openaiPort)
	}

	set(ai.KeyProvider, ai.ProviderAnthropic)
	set(ai.KeyAnthropicURL, "http://127.0.0.1:"+anthropicPort)
	set(ai.KeyAnthropicModel, "claude-sonnet-4-5")
	retry()
	task = failOnce("切到 anthropic 后在第三个死地址上失败")
	if !strings.Contains(task.Error, anthropicPort) || strings.Contains(task.Error, openaiPort) {
		t.Errorf("Error = %q, want 只点名 anthropic 端口 %s", task.Error, anthropicPort)
	}

	// An invalid provider falls back to ollama: the first leg's address answers again.
	seedRaw(t, ai.KeyProvider, "bogus")
	retry()
	task = failOnce("非法端点类型回落到 ollama")
	if !strings.Contains(task.Error, ollamaPort) || strings.Contains(task.Error, anthropicPort) {
		t.Errorf("Error = %q, want 回落 ollama 端口 %s", task.Error, ollamaPort)
	}

	if got := countSuggestions(t, picture.FileID, ai.ReviewPending); got != 0 {
		t.Errorf("四个失败任务留下 %d 条待审建议, want 0", got)
	}
}
