package ai_test

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/XingfenD/tag_file/internal/model"
	repoAI "github.com/XingfenD/tag_file/internal/repository/ai"
	"github.com/XingfenD/tag_file/internal/service/ai"
	configSvc "github.com/XingfenD/tag_file/internal/service/config"
	"github.com/XingfenD/tag_file/internal/service/serr"
	"github.com/XingfenD/tag_file/pkg/imghash/imgtest"
	"github.com/XingfenD/tag_file/pkg/videoframe"
	"gorm.io/gorm"
)

type fakeExtractor struct {
	dir    string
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

func threeFrameVideo(t *testing.T, svc *ai.Service) *model.File {
	t.Helper()
	svc.Extractor = fakeExtractor{dir: t.TempDir(), frames: [][]byte{
		imgtest.EncodeFrame(t, imgtest.TintRed, imgtest.BandBrightness(0b0000_1111)),
		imgtest.EncodeFrame(t, imgtest.TintBlue, imgtest.BandBrightness(0b1111_0000)),
		imgtest.EncodeFrame(t, imgtest.TintGreen, imgtest.BandBrightness(0b0011_0011)),
	}}
	return registerMedia(t, "v.mp4", []byte("dummy video content"))
}

const suggestionsJSON = `{"tags":[{"category":"主体","tag":"猫","value":"橘色"},{"category":"材质","tag":"皮革","value":""}]}`

const matchedJSON = `{"tags":[{"category":"主体","tag":"猫","value":"橘色"}]}`

type workerEnv struct {
	db     *gorm.DB
	config *configSvc.Service
	svc    *ai.Service
	logs   *lineBuffer
	tag    *model.Tag
}

func newWorkerEnv(t *testing.T) *workerEnv {
	t.Helper()
	t.Chdir(t.TempDir())
	setupTestDB(t)
	config := newConfigSvc(t)
	if err := config.Set(ai.KeyOllamaModel, "qwen2.5vl:7b"); err != nil {
		t.Fatalf("seed ollama_model: %v", err)
	}
	logs := captureLogs(t)
	tag := seedTagLibrary(t)
	svc := newWorkerSvc(t)
	return &workerEnv{
		db:     dbOf(t),
		config: config,
		svc:    svc,
		logs:   logs,
		tag:    tag,
	}
}

func seedTagLibrary(t *testing.T) *model.Tag {
	t.Helper()
	category, err := newCategorySvc(t).AddCategory("主体", "")
	if err != nil {
		t.Fatalf("add category: %v", err)
	}
	tag, err := newTagSvc(t).AddTag(category.CategoryID, "猫", "", 0)
	if err != nil {
		t.Fatalf("add tag: %v", err)
	}
	return tag
}

func registerMedia(t *testing.T, relPath string, content []byte) *model.File {
	t.Helper()
	if err := os.WriteFile(relPath, content, 0o644); err != nil {
		t.Fatalf("write %s: %v", relPath, err)
	}
	return seedFile(t, relPath)
}

func newestTask(t *testing.T, fileID uint) *model.AITask {
	t.Helper()
	tasks := tasksOf(t, fileID)
	if len(tasks) == 0 {
		return nil
	}
	return &tasks[len(tasks)-1]
}

func statusOf(t *testing.T, fileID uint) string {
	t.Helper()
	tasks := tasksOf(t, fileID)
	if len(tasks) == 0 {
		return ""
	}
	return tasks[len(tasks)-1].Status
}

func pendingOf(t *testing.T, fileID uint) []model.AISuggestion {
	t.Helper()
	items, err := repoAI.NewRepository(dbOf(t)).ListSuggestionsByFileIDs(ai.ReviewPending, "", []uint{fileID})
	if err != nil {
		t.Fatalf("list suggestions: %v", err)
	}
	return items
}

func newWorkerSvc(t *testing.T) *ai.Service {
	t.Helper()
	svc := newAISvc(t)
	t.Cleanup(svc.StopWorker)
	return svc
}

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
		time.Sleep(10 * time.Millisecond)
	}
}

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

func (b *lineBuffer) count() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.lines)
}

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

func captureLogs(t *testing.T) *lineBuffer {
	t.Helper()
	buf := &lineBuffer{}
	previous := log.Writer()
	log.SetOutput(buf)
	t.Cleanup(func() { log.SetOutput(previous) })
	return buf
}

type callWindow struct {
	start  time.Time
	end    time.Time
	prompt string
}

func TestWorker_ProcessesQueuedTaskAndStoresPendingSuggestions(t *testing.T) {
	env := newWorkerEnv(t)
	logs := env.logs
	matched := env.tag

	frameRed := imgtest.EncodeFrame(t, imgtest.TintRed, imgtest.BandBrightness(0b0000_1111))
	frameBlue := imgtest.EncodeFrame(t, imgtest.TintBlue, imgtest.BandBrightness(0b1111_0000))

	svc := env.svc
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

	if got := client.callCount(); got != 3 {
		t.Errorf("模型被调用 %d 次, want 3 (图片 1 次 + 视频 2 帧各 1 次)", got)
	}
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
		if invented.CategoryName != "材质" || invented.TagName != "皮革" || invented.TagValue != "" {
			t.Errorf("陌生分类的建议被改写了: %+v", invented)
		}
		if invented.MatchedTagID != nil {
			t.Errorf("「材质/皮革」不该匹配到标签: %d", *invented.MatchedTagID)
		}
	}

	if len(logs.containing("材质")) == 0 {
		t.Error("陌生分类的汇总日志缺失")
	}
}

func TestWorker_RecordsFailureAndAllowsRetry(t *testing.T) {
	env := newWorkerEnv(t)
	logs := env.logs

	svc := env.svc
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
	if task.Error == "" {
		t.Error("失败任务没有记录原因")
	}
	firstErr := task.Error
	if got := countSuggestions(t, picture.FileID, ai.ReviewPending); got != 0 {
		t.Errorf("失败任务留下 %d 条待审建议, want 0 (不写半截)", got)
	}
	if logs.count() == 0 {
		t.Error("失败没有留下操作日志")
	}

	movie := registerMedia(t, "b.mp4", []byte("dummy video content"))
	client.setFallback(matchedJSON, nil)
	svc.Extractor = fakeExtractor{err: errors.New("抽不出帧")}
	if _, err := svc.EnqueuePaths([]string{"b.mp4"}, false); err != nil {
		t.Fatalf("EnqueuePaths: %v", err)
	}
	waitFor(t, "视频任务变成 failed", func() bool { return statusOf(t, movie.FileID) == ai.TaskFailed })

	if movieTask := newestTask(t, movie.FileID); movieTask.Error == "" {
		t.Error("视频任务没有记录失败原因")
	}
	if got := countSuggestions(t, movie.FileID, ai.ReviewPending); got != 0 {
		t.Errorf("抽帧失败留下 %d 条待审建议, want 0", got)
	}
	if got := client.callCount(); got != 1 {
		t.Errorf("模型被调用 %d 次, want 1 (抽帧失败的任务不该问模型)", got)
	}

	svc.StopWorker()
	if err := svc.RetryTask(failed); err != nil {
		t.Fatalf("RetryTask: %v", err)
	}
	tasks := tasksOf(t, picture.FileID)
	if len(tasks) != 2 {
		t.Fatalf("重试后该文件有 %d 条任务, want 2", len(tasks))
	}
	if tasks[0].TaskID != failed || tasks[0].Status != ai.TaskFailed || tasks[0].Error != firstErr {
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
	env := newWorkerEnv(t)

	svc := env.svc
	svc.Extractor = fakeExtractor{}
	client := &scriptedClient{fallback: matchedJSON}
	svc.Client = client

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
	env := newWorkerEnv(t)

	const dwell = 20 * time.Millisecond

	svc := env.svc
	svc.Extractor = fakeExtractor{}
	hold := make(chan struct{})
	releaseHold := sync.OnceFunc(func() { close(hold) })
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
	}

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
	env := newWorkerEnv(t)

	svc := env.svc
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

	hold := make(chan struct{})
	releaseHold := sync.OnceFunc(func() { close(hold) })
	defer releaseHold()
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

	svc.StartWorker()
	waitFor(t, "重开后两条 queued 任务被接着跑完", func() bool {
		return statusOf(t, waiting1.FileID) == ai.TaskDone && statusOf(t, waiting2.FileID) == ai.TaskDone
	})
	svc.StopWorker()
	if got := len(client.recordedWindows()); got != 3 {
		t.Errorf("两轮总共调用 %d 次, want 3", got)
	}
}

func TestWorker_StartStopStart(t *testing.T) {
	env := newWorkerEnv(t)

	svc := env.svc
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
	svc.StopWorker()
}

func TestWorker_PerFrameCallsOneImageEach(t *testing.T) {
	env := newWorkerEnv(t)

	svc := env.svc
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
			env := newWorkerEnv(t)

			svc := env.svc
			movie := threeFrameVideo(t, svc)
			client := tc.script()
			svc.Client = client

			if _, err := svc.EnqueuePaths([]string{"v.mp4"}, false); err != nil {
				t.Fatalf("EnqueuePaths: %v", err)
			}
			svc.StartWorker()
			waitFor(t, "坏一帧的视频任务变成 done", func() bool { return statusOf(t, movie.FileID) == ai.TaskDone })
			svc.StopWorker()

			if got := client.callCount(); got != 3 {
				t.Errorf("模型被调用 %d 次, want 3 (失败帧不截断后续帧)", got)
			}
			if got := pendingOf(t, movie.FileID); len(got) != 1 {
				t.Errorf("待审建议 %d 条, want 1 (好帧的答案照常入库)", len(got))
			}
			if task := newestTask(t, movie.FileID); task.Error == "" {
				t.Error("部分帧失败的任务没有记录诊断注记")
			}
		})
	}
}

func TestWorker_AllFramesFail(t *testing.T) {
	env := newWorkerEnv(t)

	svc := env.svc
	movie := threeFrameVideo(t, svc)
	svc.Client = &scriptedClient{fallbackErr: errors.New("模型不可达")}

	if _, err := svc.EnqueuePaths([]string{"v.mp4"}, false); err != nil {
		t.Fatalf("EnqueuePaths: %v", err)
	}
	svc.StartWorker()
	waitFor(t, "全帧失败的任务变成 failed", func() bool { return statusOf(t, movie.FileID) == ai.TaskFailed })
	svc.StopWorker()

	task := newestTask(t, movie.FileID)
	if task.Error == "" {
		t.Error("全败任务没有记录失败原因")
	}
	if got := countSuggestions(t, movie.FileID, ai.ReviewPending); got != 0 {
		t.Errorf("全败任务留下 %d 条待审建议, want 0 (不写半截)", got)
	}
}

func TestWorker_MergedSetTruncatedAfterDedupe(t *testing.T) {
	env := newWorkerEnv(t)

	svc := env.svc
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
}

func TestWorker_RecognitionCreatesNoTagAndTagsNoFile(t *testing.T) {
	env := newWorkerEnv(t)

	before := tagNames(t)
	categoriesBefore := categoryNames(t)

	svc := env.svc
	svc.Extractor = fakeExtractor{}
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

func tagNames(t *testing.T) []string {
	t.Helper()
	tags, _, err := listTagsOf(t, "")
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

func TestWorker_PanicFailsTaskAndKeepsWorkerAlive(t *testing.T) {
	env := newWorkerEnv(t)

	svc := env.svc
	svc.Extractor = fakeExtractor{}
	svc.Client = &scriptedClient{fallback: matchedJSON, panics: map[int]bool{1: true}}

	broken := registerMedia(t, "a.jpg", imgtest.EncodeFrame(t, imgtest.TintRed, imgtest.BandBrightness(0b0000_1111)))
	next := registerMedia(t, "b.jpg", imgtest.EncodeFrame(t, imgtest.TintBlue, imgtest.BandBrightness(0b1111_0000)))
	if _, err := svc.EnqueuePaths([]string{"a.jpg", "b.jpg"}, false); err != nil {
		t.Fatalf("EnqueuePaths: %v", err)
	}

	svc.StartWorker()
	waitFor(t, "panic 任务失败且下一个任务照常完成", func() bool {
		return statusOf(t, broken.FileID) == ai.TaskFailed && statusOf(t, next.FileID) == ai.TaskDone
	})
	svc.StopWorker()

	task := newestTask(t, broken.FileID)
	if task.Error == "" {
		t.Error("panic 任务没有记录失败原因")
	}
	if got := countSuggestions(t, broken.FileID, ai.ReviewPending); got != 0 {
		t.Errorf("panic 任务留下 %d 条待审建议, want 0", got)
	}
	if got := countSuggestions(t, next.FileID, ai.ReviewPending); got != 1 {
		t.Errorf("后继任务有 %d 条待审建议, want 1 (worker 没被 panic 拖死)", got)
	}
}

func TestRetryTask_RestartsStaleRunningTask(t *testing.T) {
	env := newWorkerEnv(t)

	stalled := registerMedia(t, "a.jpg", imgtest.EncodeFrame(t, imgtest.TintRed, imgtest.BandBrightness(0b0000_1111)))
	queuedFile := registerMedia(t, "b.jpg", imgtest.EncodeFrame(t, imgtest.TintBlue, imgtest.BandBrightness(0b1111_0000)))
	stuck := seedTask(t, stalled.FileID, ai.TaskRunning)
	queued := seedTask(t, queuedFile.FileID, ai.TaskQueued)
	seedSuggestions(t, stuck.TaskID, stalled.FileID, ai.ReviewPending, 2)

	svc := env.svc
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

	if err := svc.RetryTask(queued.TaskID); err == nil {
		t.Error("重试 queued 任务竟然成功了")
	} else if !errors.Is(err, serr.Conflict) {
		t.Errorf("queued 任务的重试错误 = %v, want serr.Conflict", err)
	}
}

func TestRetryTask_RefusesLiveRunningTask(t *testing.T) {
	env := newWorkerEnv(t)

	svc := env.svc
	svc.Extractor = fakeExtractor{}
	hold := make(chan struct{})
	release := sync.OnceFunc(func() { close(hold) })
	defer release()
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

func derefAny(id *uint) any {
	if id == nil {
		return nil
	}
	return *id
}

func TestWorker_EmptyModelConfigFailsPerProvider(t *testing.T) {
	for _, provider := range []string{ai.ProviderOllama, ai.ProviderOpenAI, ai.ProviderAnthropic} {
		t.Run(provider, func(t *testing.T) {
			env := newWorkerEnv(t)
			if err := env.config.Set(ai.KeyProvider, provider); err != nil {
				t.Fatalf("set ai_provider: %v", err)
			}
			if provider == ai.ProviderOllama {
				if err := env.config.Set(ai.KeyOllamaModel, ""); err != nil {
					t.Fatalf("clear ollama_model: %v", err)
				}
			}

			svc := env.svc
			svc.Extractor = fakeExtractor{}
			client := &scriptedClient{fallback: matchedJSON}
			svc.Client = client

			picture := registerMedia(t, "a.jpg", imgtest.EncodeFrame(t, imgtest.TintRed, imgtest.BandBrightness(0b0000_1111)))
			if _, err := svc.EnqueuePaths([]string{"a.jpg"}, false); err != nil {
				t.Fatalf("EnqueuePaths: %v", err)
			}
			svc.StartWorker()
			waitFor(t, "缺模型名的任务变成 failed", func() bool { return statusOf(t, picture.FileID) == ai.TaskFailed })

			if got := countSuggestions(t, picture.FileID, ai.ReviewPending); got != 0 {
				t.Errorf("失败任务留下 %d 条待审建议, want 0", got)
			}
			svc.StopWorker()
			if got := client.callCount(); got != 0 {
				t.Errorf("模型被调用 %d 次, want 0 (配置缺失要在建客户端之前就拦下)", got)
			}
		})
	}
}

func TestWorker_ProviderDispatchFollowsConfig(t *testing.T) {
	env := newWorkerEnv(t)

	svc := env.svc
	svc.Extractor = fakeExtractor{}
	config := env.config
	set := func(key, value string) {
		t.Helper()
		if err := config.Set(key, value); err != nil {
			t.Fatalf("set %s: %v", key, err)
		}
	}

	var ollamaHits, openaiHits, anthropicHits atomic.Int32
	probe := func(hits *atomic.Int32) *httptest.Server {
		t.Helper()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			http.Error(w, "endpoint unavailable", http.StatusServiceUnavailable)
		}))
		t.Cleanup(srv.Close)
		return srv
	}
	ollamaSrv := probe(&ollamaHits)
	openaiSrv := probe(&openaiHits)
	anthropicSrv := probe(&anthropicHits)

	picture := registerMedia(t, "a.jpg", imgtest.EncodeFrame(t, imgtest.TintRed, imgtest.BandBrightness(0b0000_1111)))
	result, err := svc.EnqueuePaths([]string{"a.jpg"}, false)
	if err != nil {
		t.Fatalf("EnqueuePaths: %v", err)
	}
	if len(result.Queued) != 1 {
		t.Fatalf("queued %d tasks, want 1 (skipped: %+v)", len(result.Queued), result.Skipped)
	}

	failOnce := func(why string) {
		t.Helper()
		svc.StartWorker()
		waitFor(t, why, func() bool { return statusOf(t, picture.FileID) == ai.TaskFailed })
		svc.StopWorker()
	}
	retry := func() {
		t.Helper()
		if err := svc.RetryTask(result.Queued[0]); err != nil {
			t.Fatalf("RetryTask: %v", err)
		}
	}
	only := func(why string, want *atomic.Int32, others ...*atomic.Int32) {
		t.Helper()
		if want.Load() == 0 {
			t.Errorf("%s: selected provider got no request", why)
		}
		for _, other := range others {
			if got := other.Load(); got != 0 {
				t.Errorf("%s: unexpected provider got %d request(s)", why, got)
			}
		}
		want.Store(0)
		for _, other := range others {
			other.Store(0)
		}
	}

	set(ai.KeyOllamaURL, ollamaSrv.URL)
	failOnce("default ollama endpoint fails")
	only("default ollama", &ollamaHits, &openaiHits, &anthropicHits)

	set(ai.KeyProvider, ai.ProviderOpenAI)
	set(ai.KeyOpenAIURL, openaiSrv.URL)
	set(ai.KeyOpenAIModel, "gpt-4o")
	retry()
	failOnce("openai endpoint fails")
	only("openai", &openaiHits, &ollamaHits, &anthropicHits)

	set(ai.KeyProvider, ai.ProviderAnthropic)
	set(ai.KeyAnthropicURL, anthropicSrv.URL)
	set(ai.KeyAnthropicModel, "claude-sonnet-4-5")
	retry()
	failOnce("anthropic endpoint fails")
	only("anthropic", &anthropicHits, &ollamaHits, &openaiHits)

	seedRaw(t, ai.KeyProvider, "bogus")
	retry()
	failOnce("invalid provider falls back to ollama")
	only("invalid provider fallback", &ollamaHits, &openaiHits, &anthropicHits)

	if got := countSuggestions(t, picture.FileID, ai.ReviewPending); got != 0 {
		t.Errorf("四个失败任务留下 %d 条待审建议, want 0", got)
	}
}
