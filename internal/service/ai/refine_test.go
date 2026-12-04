package ai_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/XingfenD/tag_file/internal/model"
	repoAI "github.com/XingfenD/tag_file/internal/repository/ai"
	"github.com/XingfenD/tag_file/internal/service/ai"
	"github.com/XingfenD/tag_file/internal/service/serr"
	"github.com/XingfenD/tag_file/pkg/imghash/imgtest"
)

// scriptedClient is the shared fake for both stages: it records the prompt,
// image count and time window of every call, and can return per-call answers
// or errors, hold a call, or panic. The two-stage tests need to see what each
// model was handed; the worker tests use the same type for ordering and
// lifecycle checks.
type scriptedClient struct {
	mu          sync.Mutex
	outs        map[int]string // 1-based 调用序号 → 答案
	errs        map[int]error  // 1-based 调用序号 → 错误, 优先于 outs
	panics      map[int]bool   // 1-based 调用序号 → 在返回前 panic
	fallback    string
	fallbackErr error // 未逐调用指定时: 每次调用的默认错误
	dwell       time.Duration
	hold        chan struct{} // 非 nil 时, 第 holdFrom 次及之后的调用阻塞到它关闭
	holdFrom    int
	calls       int
	prompts     []string
	imgCounts   []int
	windows     []callWindow
}

func (c *scriptedClient) Recognize(ctx context.Context, prompt string, imgs [][]byte) (string, error) {
	c.mu.Lock()
	c.calls++
	c.prompts = append(c.prompts, prompt)
	c.imgCounts = append(c.imgCounts, len(imgs))
	index := len(c.windows)
	c.windows = append(c.windows, callWindow{start: time.Now(), prompt: prompt})
	n := c.calls
	shouldPanic := c.panics[n]
	err, hasErr := c.errs[n]
	out, hasOut := c.outs[n]
	fallback, fallbackErr := c.fallback, c.fallbackErr
	c.mu.Unlock()

	if shouldPanic {
		panic("故意炸一下")
	}
	if c.dwell > 0 {
		time.Sleep(c.dwell)
	}
	if c.hold != nil && index >= c.holdFrom {
		<-c.hold
	}

	c.mu.Lock()
	c.windows[index].end = time.Now()
	c.mu.Unlock()

	if hasErr {
		return "", err
	}
	if hasOut {
		return out, nil
	}
	return fallback, fallbackErr
}

// setFallback swaps the default answer under the mutex: a live worker may read
// it between polls.
func (c *scriptedClient) setFallback(out string, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.fallback, c.fallbackErr = out, err
}

func (c *scriptedClient) callCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.calls
}

func (c *scriptedClient) recordedPrompts() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.prompts...)
}

func (c *scriptedClient) recordedImageCounts() []int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]int(nil), c.imgCounts...)
}

// recordedWindows copies the call windows out under the mutex so the caller can
// inspect them while the worker is still running.
func (c *scriptedClient) recordedWindows() []callWindow {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]callWindow(nil), c.windows...)
}

// enableRefine switches the second stage on through the config table itself,
// exactly the way the WebUI config page does: an endpoint with a model name.
// The URL is left at its default because every test injects RefineClient.
func enableRefine(t *testing.T) {
	t.Helper()
	config := newConfigSvc()
	if err := config.Set(ai.KeyRefineProvider, ai.ProviderOpenAI); err != nil {
		t.Fatalf("set %s: %v", ai.KeyRefineProvider, err)
	}
	if err := config.Set(ai.KeyRefineOpenAIModel, "gpt-4o"); err != nil {
		t.Fatalf("set %s: %v", ai.KeyRefineOpenAIModel, err)
	}
}

// frameCodes returns n band codes that survive the dedupe filter pairwise: two
// codes of equal parity differ in at least two of the eight bands (their XOR
// has even popcount), and two bands apart is 16 of the 64 hash bits, above the
// default threshold of 10 — the mechanism pinned by TestFilterSimilarFrames.
func frameCodes(t *testing.T, n int) []uint8 {
	t.Helper()
	codes := make([]uint8, 0, n)
	for code := 0; code < 256 && len(codes) < n; code++ {
		if strings.Count(fmt.Sprintf("%08b", code), "1")%2 == 0 {
			codes = append(codes, uint8(code))
		}
	}
	if len(codes) < n {
		t.Fatalf("只有 %d 个互异帧码, want %d", len(codes), n)
	}
	return codes
}

// nFrameVideo registers a video whose fake extraction is n mutually distinct
// frames, and raises ai_max_frames past its default of 10 so the filter really
// keeps all of them.
func nFrameVideo(t *testing.T, svc *ai.Service, n int) *model.File {
	t.Helper()
	if err := newConfigSvc().Set(ai.KeyMaxFrames, "200"); err != nil {
		t.Fatalf("set %s: %v", ai.KeyMaxFrames, err)
	}
	frames := make([][]byte, 0, n)
	for _, code := range frameCodes(t, n) {
		frames = append(frames, imgtest.EncodeFrame(t, imgtest.TintGray, imgtest.BandBrightness(code)))
	}
	svc.Extractor = fakeExtractor{dir: t.TempDir(), frames: frames}
	return registerMedia(t, "v.mp4", []byte("dummy video content"))
}

// seedSourceFrames writes the raw answers a finished vision task left behind,
// the state a re-refine task reads.
func seedSourceFrames(t *testing.T, taskID, fileID uint, raws ...string) {
	t.Helper()
	repo := repoAI.NewRepository(testDB)
	for i, raw := range raws {
		output := &model.AIFrameOutput{TaskID: taskID, FileID: fileID, FrameIndex: i + 1, RawText: raw}
		if err := repo.CreateFrameOutput(output); err != nil {
			t.Fatalf("seed frame output: %v", err)
		}
	}
}

// seedRefineTask queues a re-refine task over sourceTaskID's stored raws.
func seedRefineTask(t *testing.T, fileID, sourceTaskID uint) *model.AITask {
	t.Helper()
	task := &model.AITask{FileID: fileID, Status: ai.TaskQueued, SourceTaskID: sourceTaskID}
	if err := repoAI.NewRepository(testDB).CreateTask(task); err != nil {
		t.Fatalf("seed refine task: %v", err)
	}
	return task
}

func frameOutputsOf(t *testing.T, taskID uint) []model.AIFrameOutput {
	t.Helper()
	outputs, err := repoAI.NewRepository(testDB).ListFrameOutputs(taskID)
	if err != nil {
		t.Fatalf("list frame outputs: %v", err)
	}
	return outputs
}

// TestRecognize_OffModeRegression is the contract of the split: with the refine
// endpoint off, a run where frame 1 answers valid JSON and frame 2 answers prose
// must still land on done with frame 1's suggestion alone, the partial-failure
// note carrying the failure ratio and first cause, and BOTH raw answers in the
// frame table — the malformed one included, because storing it verbatim is the
// point of the split.
func TestRecognize_OffModeRegression(t *testing.T) {
	workerFixture(t)
	captureLogs(t)
	seedTagLibrary(t)

	const malformed = "这不是 JSON"

	svc := newAISvc()
	defer svc.StopWorker()
	svc.Extractor = fakeExtractor{dir: t.TempDir(), frames: [][]byte{
		imgtest.EncodeFrame(t, imgtest.TintRed, imgtest.BandBrightness(0b0000_1111)),
		imgtest.EncodeFrame(t, imgtest.TintBlue, imgtest.BandBrightness(0b1111_0000)),
	}}
	svc.Client = &scriptedClient{outs: map[int]string{1: matchedJSON, 2: malformed}}

	movie := registerMedia(t, "v.mp4", []byte("dummy video content"))
	if _, err := svc.EnqueuePaths([]string{"v.mp4"}, false); err != nil {
		t.Fatalf("EnqueuePaths: %v", err)
	}
	svc.StartWorker()
	waitFor(t, "单段任务变成 done", func() bool { return statusOf(t, movie.FileID) == ai.TaskDone })
	svc.StopWorker()

	task := newestTask(t, movie.FileID)
	// 注记须带失败/喂入比例, 并把首条解析错误原样捎上; 具体句式不是契约。
	_, parseErr := ai.ParseSuggestions(malformed)
	if parseErr == nil {
		t.Fatal("畸形串竟然解析成功了, 这条回归断言失去了对象")
	}
	if !strings.Contains(task.Error, "1/2") {
		t.Errorf("Error = %q, want 含失败比例 1/2", task.Error)
	}
	if !strings.Contains(task.Error, parseErr.Error()) {
		t.Errorf("Error = %q, want 首条原因 %q 保留在注记里", task.Error, parseErr)
	}
	if got := pendingOf(t, movie.FileID); len(got) != 1 || got[0].TagName != "猫" {
		t.Errorf("待审建议 = %+v, want 1 条「主体/猫」(只有帧 1 的答案)", got)
	}
	if got := task.FrameCount; got != 2 {
		t.Errorf("FrameCount = %d, want 2", got)
	}
	if task.RefineStatus != "" {
		t.Errorf("RefineStatus = %q, want 单段任务恒 ''", task.RefineStatus)
	}

	outputs := frameOutputsOf(t, task.TaskID)
	if len(outputs) != 2 {
		t.Fatalf("原文 %d 行, want 2 (畸形帧也要落库)", len(outputs))
	}
	if outputs[0].FrameIndex != 1 || outputs[0].RawText != matchedJSON {
		t.Errorf("第 1 行 = %+v, want FrameIndex=1 且 RawText 逐字为帧 1 答案", outputs[0])
	}
	if outputs[1].FrameIndex != 2 || outputs[1].RawText != malformed {
		t.Errorf("第 2 行 = %+v, want FrameIndex=2 且 RawText 逐字为畸形答案", outputs[1])
	}
}

// TestRecognize_OnModeFreePromptAndRefine pins the two-stage shape: the vision
// model gets the free-text prompt (no output contract anywhere in it), the
// refine model gets one text-only call carrying the library and both frames'
// stored raws, and the suggestions come from the refine answer alone.
func TestRecognize_OnModeFreePromptAndRefine(t *testing.T) {
	workerFixture(t)
	captureLogs(t)
	seedTagLibrary(t)
	enableRefine(t)

	const freeText = "画面里有一只橘色的猫躺在沙滩上, 背景是海浪。"

	svc := newAISvc()
	defer svc.StopWorker()
	svc.Extractor = fakeExtractor{dir: t.TempDir(), frames: [][]byte{
		imgtest.EncodeFrame(t, imgtest.TintRed, imgtest.BandBrightness(0b0000_1111)),
		imgtest.EncodeFrame(t, imgtest.TintBlue, imgtest.BandBrightness(0b1111_0000)),
	}}
	vision := &scriptedClient{fallback: freeText}
	refine := &scriptedClient{fallback: suggestionsJSON}
	svc.Client = vision
	svc.RefineClient = refine

	movie := registerMedia(t, "v.mp4", []byte("dummy video content"))
	if _, err := svc.EnqueuePaths([]string{"v.mp4"}, false); err != nil {
		t.Fatalf("EnqueuePaths: %v", err)
	}
	svc.StartWorker()
	waitFor(t, "两段任务变成 done", func() bool { return statusOf(t, movie.FileID) == ai.TaskDone })
	svc.StopWorker()

	if got := vision.callCount(); got != 2 {
		t.Errorf("识图被调用 %d 次, want 2 (逐帧各一次)", got)
	}
	if got := vision.recordedImageCounts(); !sameCounts(got, []int{1, 1}) {
		t.Errorf("识图各次调用的图片数 = %v, want 每帧各 1 张", got)
	}
	// 自由描述提示词不夹带输出契约, 也不夹带标签库: 用种子分类名当标签库探针。
	for i, prompt := range vision.recordedPrompts() {
		if strings.Contains(prompt, `"category"`) {
			t.Errorf("识图第 %d 次调用的提示词带着 JSON 契约, want 自由文本提示词", i+1)
		}
		if strings.Contains(prompt, "主体") {
			t.Errorf("识图第 %d 次调用的提示词带着标签库, want 自由文本提示词", i+1)
		}
	}

	if got := refine.callCount(); got != 1 {
		t.Fatalf("整理被调用 %d 次, want 1 (两帧一批)", got)
	}
	if got := refine.recordedImageCounts(); !sameCounts(got, []int{0}) {
		t.Errorf("整理调用的图片数 = %v, want 纯文本调用 (0 张)", got)
	}
	prompt := refine.recordedPrompts()[0]
	for _, want := range []string{
		`{"tags":[{"category"`, // 契约随整理端走
		"主体",                   // 标签库分类
		"猫",                    // 标签库标签
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("整理提示词缺少 %q", want)
		}
	}
	if got := strings.Count(prompt, freeText); got != 2 {
		t.Errorf("整理提示词带 %d 份帧原文, want 2 (两帧各一份)", got)
	}

	// 建议来自整理输出(主体/猫 + 陌生的材质/皮革), 而不是识图自由文本。
	suggestions := pendingOf(t, movie.FileID)
	if len(suggestions) != 2 {
		t.Fatalf("待审建议 %d 条, want 2 (整理输出两条)", len(suggestions))
	}
	if suggestions[0].CategoryName != "主体" || suggestions[0].TagName != "猫" || suggestions[1].CategoryName != "材质" {
		t.Errorf("建议来自识图原文而不是整理输出: %+v", suggestions)
	}

	task := newestTask(t, movie.FileID)
	if task.RefineStatus != ai.RefineDone {
		t.Errorf("RefineStatus = %q, want %q", task.RefineStatus, ai.RefineDone)
	}
	if task.Error != "" {
		t.Errorf("Error = %q, want 两段全成功无注记", task.Error)
	}
	outputs := frameOutputsOf(t, task.TaskID)
	if len(outputs) != 2 {
		t.Fatalf("原文 %d 行, want 2", len(outputs))
	}
	for _, output := range outputs {
		if output.RawText != freeText {
			t.Errorf("帧 %d 原文 = %q, want 识图自由文本逐字入库", output.FrameIndex, output.RawText)
		}
	}
}

// TestRefineBatched_PromptLibraryErrorDoesNotLeavePending pins stage two's
// entry order: a prompt-library failure fails the task before markRefinePending,
// so a terminal failure never carries the UI's in-progress refine status.
func TestRefineBatched_PromptLibraryErrorDoesNotLeavePending(t *testing.T) {
	workerFixture(t)
	captureLogs(t)
	seedTagLibrary(t)
	enableRefine(t)

	svc := newAISvc()
	defer svc.StopWorker()
	svc.Extractor = fakeExtractor{dir: t.TempDir(), frames: [][]byte{
		imgtest.EncodeFrame(t, imgtest.TintRed, imgtest.BandBrightness(0b0000_1111)),
	}}
	svc.Client = &scriptedClient{fallback: "画面里有一只橘色的猫躺在沙滩上。"}
	svc.RefineClient = &scriptedClient{fallback: suggestionsJSON}

	movie := registerMedia(t, "v.mp4", []byte("dummy video content"))
	if _, err := svc.EnqueuePaths([]string{"v.mp4"}, false); err != nil {
		t.Fatalf("EnqueuePaths: %v", err)
	}
	// Stage one uses the free prompt, so it still produces raw text; the library
	// read at stage two's head is what fails.
	if err := testDB.Migrator().DropTable(&model.Tag{}); err != nil {
		t.Fatalf("drop tags table: %v", err)
	}

	svc.StartWorker()
	waitFor(t, "提示词构建失败后任务变成 failed", func() bool {
		return statusOf(t, movie.FileID) == ai.TaskFailed
	})
	svc.StopWorker()

	task := newestTask(t, movie.FileID)
	if task.Status != ai.TaskFailed {
		t.Fatalf("Status = %q, want %q", task.Status, ai.TaskFailed)
	}
	if task.RefineStatus != "" {
		t.Fatalf("RefineStatus = %q, want 阶段二尚未开始时的空值", task.RefineStatus)
	}
	if got := len(frameOutputsOf(t, task.TaskID)); got != 1 {
		t.Fatalf("frame outputs = %d, want 1 (stage one must have stored its raw)", got)
	}
}

// sameCounts compares a recorded per-call image-count sequence positionally:
// the worker is serial, so the fake's record order is exact.
func sameCounts(got, want []int) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// TestRecognize_OnModeChunking pins the batching: 25 stored frames become two
// refine calls (20 + 5), each prompt carries exactly its own batch's frame
// texts, and the cross-batch merge dedupes the shared tag into one suggestion.
func TestRecognize_OnModeChunking(t *testing.T) {
	workerFixture(t)
	captureLogs(t)
	seedTagLibrary(t)
	enableRefine(t)

	const visionRaw = "一批互异帧的自由观察记录。"

	svc := newAISvc()
	defer svc.StopWorker()
	movie := nFrameVideo(t, svc, 25)
	vision := &scriptedClient{fallback: visionRaw}
	refine := &scriptedClient{outs: map[int]string{
		1: tagsPayload("A", 2),
		2: `{"tags":[{"category":"主体","tag":"A1","value":"值1"},{"category":"主体","tag":"A2","value":"值2"}]}`,
	}}
	svc.Client = vision
	svc.RefineClient = refine

	if _, err := svc.EnqueuePaths([]string{"v.mp4"}, false); err != nil {
		t.Fatalf("EnqueuePaths: %v", err)
	}
	svc.StartWorker()
	waitFor(t, "25 帧任务变成 done", func() bool { return statusOf(t, movie.FileID) == ai.TaskDone })
	svc.StopWorker()

	if got := vision.callCount(); got != 25 {
		t.Errorf("识图被调用 %d 次, want 25 (每帧一次)", got)
	}
	if got := refine.callCount(); got != 2 {
		t.Fatalf("整理被调用 %d 次, want 2 (20 + 5 两批)", got)
	}
	prompts := refine.recordedPrompts()
	// 两批都喂同一句原文, 出现次数就是各批带着的帧数。
	if got := strings.Count(prompts[0], visionRaw); got != 20 {
		t.Errorf("第 1 批提示词带 %d 帧原文, want 20", got)
	}
	if got := strings.Count(prompts[1], visionRaw); got != 5 {
		t.Errorf("第 2 批提示词带 %d 帧原文, want 5", got)
	}

	// A0+A1(批 1) 与 A1+A2(批 2) 跨批合并去重 → 恰好 3 条。
	suggestions := pendingOf(t, movie.FileID)
	if len(suggestions) != 3 {
		t.Fatalf("待审建议 %d 条, want 3 (A0/A1/A2, 共享的 A1 去重)", len(suggestions))
	}
	names := make([]string, 0, len(suggestions))
	for _, item := range suggestions {
		names = append(names, item.TagName)
	}
	want := []string{"A0", "A1", "A2"}
	sortStrings(names)
	if !equalNames(names, want) {
		t.Errorf("建议标签 = %v, want %v", names, want)
	}

	task := newestTask(t, movie.FileID)
	if task.FrameCount != 25 {
		t.Errorf("FrameCount = %d, want 25", task.FrameCount)
	}
	if task.RefineStatus != ai.RefineDone {
		t.Errorf("RefineStatus = %q, want %q", task.RefineStatus, ai.RefineDone)
	}
}

// sortStrings is the tiny helper the multiset-free ordering assertion needs.
func sortStrings(names []string) {
	for i := 1; i < len(names); i++ {
		for j := i; j > 0 && names[j] < names[j-1]; j-- {
			names[j], names[j-1] = names[j-1], names[j]
		}
	}
}

// TestRecognize_OnModeChunkPartialFailure pins the batch-level translation of
// partial success: the second batch's refine call errors, the first batch's
// suggestions still land, the task lands on done, the Error names the lost
// batch's frame span (21、30) with the batch-level ratio, and RefineStatus
// still says done — the lost raws stay in the table for a cheap re-refine.
func TestRecognize_OnModeChunkPartialFailure(t *testing.T) {
	workerFixture(t)
	captureLogs(t)
	seedTagLibrary(t)
	enableRefine(t)

	svc := newAISvc()
	defer svc.StopWorker()
	movie := nFrameVideo(t, svc, 30)
	refine := &scriptedClient{
		outs: map[int]string{1: tagsPayload("A", 2)},
		errs: map[int]error{2: errors.New("整理端点超时")},
	}
	svc.Client = &scriptedClient{fallback: "自由观察记录。"}
	svc.RefineClient = refine

	if _, err := svc.EnqueuePaths([]string{"v.mp4"}, false); err != nil {
		t.Fatalf("EnqueuePaths: %v", err)
	}
	svc.StartWorker()
	waitFor(t, "坏一批的任务变成 done", func() bool { return statusOf(t, movie.FileID) == ai.TaskDone })
	svc.StopWorker()

	suggestions := pendingOf(t, movie.FileID)
	if len(suggestions) != 2 {
		t.Fatalf("待审建议 %d 条, want 2 (第 1 批照常入库)", len(suggestions))
	}
	task := newestTask(t, movie.FileID)
	for _, want := range []string{"21-30", "1/2", "整理端点超时"} {
		if !strings.Contains(task.Error, want) {
			t.Errorf("Error = %q, want it to mention %q", task.Error, want)
		}
	}
	if task.RefineStatus != ai.RefineDone {
		t.Errorf("RefineStatus = %q, want %q (部分成功仍是完成)", task.RefineStatus, ai.RefineDone)
	}
	if got := len(frameOutputsOf(t, task.TaskID)); got != 30 {
		t.Errorf("原文 %d 行, want 30 (丢的只是批, 不是原文)", got)
	}
}

// TestRecognize_OnModeAllChunksFail pins the other half: every batch failing
// is a failed task — no suggestions, the underlying cause preserved in the
// Error, the raws intact, and RefineStatus=failed to mark the cheap retry.
func TestRecognize_OnModeAllChunksFail(t *testing.T) {
	workerFixture(t)
	captureLogs(t)
	seedTagLibrary(t)
	enableRefine(t)

	svc := newAISvc()
	defer svc.StopWorker()
	movie := nFrameVideo(t, svc, 25)
	svc.Client = &scriptedClient{fallback: "自由观察记录。"}
	svc.RefineClient = &scriptedClient{fallbackErr: errors.New("整理端点不可达")}

	if _, err := svc.EnqueuePaths([]string{"v.mp4"}, false); err != nil {
		t.Fatalf("EnqueuePaths: %v", err)
	}
	svc.StartWorker()
	waitFor(t, "全批皆败的任务变成 failed", func() bool { return statusOf(t, movie.FileID) == ai.TaskFailed })
	svc.StopWorker()

	task := newestTask(t, movie.FileID)
	if !strings.Contains(task.Error, "整理端点不可达") {
		t.Errorf("Error = %q, want 首条原因保留", task.Error)
	}
	if got := countSuggestions(t, movie.FileID, ai.ReviewPending); got != 0 {
		t.Errorf("全败任务留下 %d 条待审建议, want 0 (不写半套)", got)
	}
	if task.RefineStatus != ai.RefineFailed {
		t.Errorf("RefineStatus = %q, want %q", task.RefineStatus, ai.RefineFailed)
	}
	outputs := frameOutputsOf(t, task.TaskID)
	if len(outputs) != 25 {
		t.Fatalf("原文 %d 行, want 25 行完好 (整理失败不毁原文)", len(outputs))
	}
}

// TestRecognize_OnModeRefineModelClearedAtExecution is the pipeline-side twin
// of TestRecognize_RefineTaskEndpointOffAtExecution: refine on (openai + model)
// when the task is enqueued, the model name cleared before the worker claims
// it. recognize snapshots Settings once, so "cleared before stage two runs" is
// achieved with the same StartWorker-after-config-flip ordering the off test
// uses. The model check lands at refineBatched's head: stage one has already
// archived every frame (those rows must survive), stage two never makes a call.
func TestRecognize_OnModeRefineModelClearedAtExecution(t *testing.T) {
	workerFixture(t)
	captureLogs(t)
	seedTagLibrary(t)
	enableRefine(t)

	svc := newAISvc()
	defer svc.StopWorker()
	movie := nFrameVideo(t, svc, 2)
	vision := &scriptedClient{fallback: "自由观察记录。"}
	refine := &scriptedClient{fallback: suggestionsJSON}
	svc.Client = vision
	svc.RefineClient = refine

	if _, err := svc.EnqueuePaths([]string{"v.mp4"}, false); err != nil {
		t.Fatalf("EnqueuePaths: %v", err)
	}
	// 入队之后、worker 认领之前清空整理模型名(端点保持开启)。
	if err := newConfigSvc().Set(ai.KeyRefineOpenAIModel, ""); err != nil {
		t.Fatalf("clear %s: %v", ai.KeyRefineOpenAIModel, err)
	}

	svc.StartWorker()
	waitFor(t, "整理模型被清空的两段任务变成 failed", func() bool { return statusOf(t, movie.FileID) == ai.TaskFailed })
	svc.StopWorker()

	task := newestTask(t, movie.FileID)
	// 错误须点名缺模型名的端点(provider 身份), 其余措辞不是契约。
	if !strings.Contains(task.Error, "OpenAI") {
		t.Errorf("Error = %q, want 点名 OpenAI 端点", task.Error)
	}
	if got := vision.callCount(); got != 2 {
		t.Errorf("识图被调用 %d 次, want 2 (阶段一在失败之前已完成)", got)
	}
	if got := refine.callCount(); got != 0 {
		t.Errorf("整理被调用 %d 次, want 0 (模型名检查先于任何整理调用)", got)
	}
	if count := countSuggestions(t, movie.FileID, ai.ReviewPending); count != 0 {
		t.Errorf("失败任务留下 %d 条待审建议, want 0", count)
	}
	if got := len(frameOutputsOf(t, task.TaskID)); got != 2 {
		t.Errorf("原文 %d 行, want 2 行完好 (阶段二失败不毁阶段一的归档)", got)
	}
}

// TestRecognize_RefineTaskSkipsVision pins the second entry: a queued task
// with SourceTaskID runs stage two over the source's stored raws without ever
// touching the vision endpoint, keeps the source's FrameCount, and writes its
// own suggestions.
func TestRecognize_RefineTaskSkipsVision(t *testing.T) {
	workerFixture(t)
	captureLogs(t)
	seedTagLibrary(t)
	enableRefine(t)

	file := seedFile(t, "a.jpg")
	source := seedTask(t, file.FileID, ai.TaskDone)
	if err := repoAI.NewRepository(testDB).UpdateTask(source).SetFrameCount(7).Exec(); err != nil {
		t.Fatalf("seed source frame count: %v", err)
	}
	seedSourceFrames(t, source.TaskID, file.FileID, "第 1 帧的自由原文", "第 2 帧的自由原文")

	svc := newAISvc()
	defer svc.StopWorker()
	vision := &scriptedClient{fallback: matchedJSON}
	svc.Client = vision
	svc.RefineClient = &scriptedClient{fallback: suggestionsJSON}

	refine := seedRefineTask(t, file.FileID, source.TaskID)
	svc.StartWorker()
	waitFor(t, "重整理任务变成 done", func() bool { return statusOf(t, file.FileID) == ai.TaskDone })
	svc.StopWorker()

	if got := vision.callCount(); got != 0 {
		t.Errorf("识图端点被调用 %d 次, want 0 (重整理不重跑 GPU)", got)
	}

	task := newestTask(t, file.FileID)
	if task.TaskID != refine.TaskID {
		t.Fatalf("完成的是任务 %d, want 重整理任务 %d", task.TaskID, refine.TaskID)
	}
	got := pendingOf(t, file.FileID)
	if len(got) != 2 {
		t.Fatalf("待审建议 %d 条, want 2 (整理输出两条, 属于重整理任务自己)", len(got))
	}
	for _, item := range got {
		if item.TaskID != refine.TaskID {
			t.Errorf("建议 %s/%s 的 TaskID = %d, want %d", item.CategoryName, item.TagName, item.TaskID, refine.TaskID)
		}
	}
	if task.FrameCount != 7 {
		t.Errorf("FrameCount = %d, want 沿用源任务的 7", task.FrameCount)
	}
	if task.RefineStatus != ai.RefineDone {
		t.Errorf("RefineStatus = %q, want %q", task.RefineStatus, ai.RefineDone)
	}
	if task.Error != "" {
		t.Errorf("Error = %q, want 全成功无注记", task.Error)
	}
	// 原文属于源任务, 重整理任务不复制行。
	if got := len(frameOutputsOf(t, refine.TaskID)); got != 0 {
		t.Errorf("重整理任务自己名下有 %d 行原文, want 0", got)
	}
}

// TestRecognize_RefineTaskDerivesFrameCount: a source row whose FrameCount was
// never written (stage one failed after storing raws) must not make the rerun
// report zero frames.
func TestRecognize_RefineTaskDerivesFrameCount(t *testing.T) {
	workerFixture(t)
	captureLogs(t)
	seedTagLibrary(t)
	enableRefine(t)

	file := seedFile(t, "a.jpg")
	source := seedTask(t, file.FileID, ai.TaskDone)
	seedSourceFrames(t, source.TaskID, file.FileID, "第 1 帧", "第 2 帧", "第 3 帧")

	svc := newAISvc()
	defer svc.StopWorker()
	svc.RefineClient = &scriptedClient{fallback: suggestionsJSON}

	refine := seedRefineTask(t, file.FileID, source.TaskID)
	svc.StartWorker()
	waitFor(t, "重整理任务变成 done", func() bool { return statusOf(t, file.FileID) == ai.TaskDone })
	svc.StopWorker()

	task := newestTask(t, file.FileID)
	if task.TaskID != refine.TaskID {
		t.Fatalf("完成的是任务 %d, want 重整理任务 %d", task.TaskID, refine.TaskID)
	}
	if task.FrameCount != 3 {
		t.Errorf("FrameCount = %d, want 3 (源任务缺值时按原文行数补齐)", task.FrameCount)
	}
}

// TestRecognize_RefineTaskSourceGone: a re-refine task whose source row is
// gone (deleted, or never existed) fails naming the missing raws — the state
// the two-stage design promises when the source was deleted out from under the queue.
func TestRecognize_RefineTaskSourceGone(t *testing.T) {
	workerFixture(t)
	captureLogs(t)
	seedTagLibrary(t)
	enableRefine(t)

	file := seedFile(t, "a.jpg")

	svc := newAISvc()
	defer svc.StopWorker()
	svc.Client = &scriptedClient{fallback: matchedJSON}
	svc.RefineClient = &scriptedClient{fallback: suggestionsJSON}

	task := seedRefineTask(t, file.FileID, 999999)
	svc.StartWorker()
	waitFor(t, "源不存在的重整理任务变成 failed", func() bool { return statusOf(t, file.FileID) == ai.TaskFailed })
	svc.StopWorker()

	got := newestTask(t, file.FileID)
	if got.TaskID != task.TaskID {
		t.Fatalf("失败的是任务 %d, want %d", got.TaskID, task.TaskID)
	}
	if got.Status != ai.TaskFailed || got.Error == "" {
		t.Errorf("Status/Error = %q/%q, want failed 且带失败原因", got.Status, got.Error)
	}
	if count := countSuggestions(t, file.FileID, ai.ReviewPending); count != 0 {
		t.Errorf("失败任务留下 %d 条待审建议, want 0", count)
	}
}

// TestRecognize_RefineTaskEndpointOffAtExecution pins the per-task client
// precedent for the refine endpoint: switched to off after the task was
// enqueued, the run must fail saying so rather than quietly falling back to
// the single-stage parse.
func TestRecognize_RefineTaskEndpointOffAtExecution(t *testing.T) {
	workerFixture(t)
	captureLogs(t)
	seedTagLibrary(t)
	enableRefine(t)

	file := seedFile(t, "a.jpg")
	source := seedTask(t, file.FileID, ai.TaskDone)
	seedSourceFrames(t, source.TaskID, file.FileID, "第 1 帧的自由原文")

	svc := newAISvc()
	defer svc.StopWorker()
	svc.Client = &scriptedClient{fallback: matchedJSON}
	svc.RefineClient = &scriptedClient{fallback: suggestionsJSON}

	task := seedRefineTask(t, file.FileID, source.TaskID)

	// 建任务之后、执行之前把整理端点切回 off。
	if err := newConfigSvc().Set(ai.KeyRefineProvider, ai.RefineOff); err != nil {
		t.Fatalf("set %s off: %v", ai.KeyRefineProvider, err)
	}

	svc.StartWorker()
	waitFor(t, "整理端点被关后的重整理任务变成 failed", func() bool { return statusOf(t, file.FileID) == ai.TaskFailed })
	svc.StopWorker()

	got := newestTask(t, file.FileID)
	if got.TaskID != task.TaskID {
		t.Fatalf("失败的是任务 %d, want %d", got.TaskID, task.TaskID)
	}
	if got.Status != ai.TaskFailed || got.Error == "" {
		t.Errorf("Status/Error = %q/%q, want failed 且带失败原因", got.Status, got.Error)
	}
	if count := countSuggestions(t, file.FileID, ai.ReviewPending); count != 0 {
		t.Errorf("失败任务留下 %d 条待审建议, want 0", count)
	}
	if got := len(frameOutputsOf(t, source.TaskID)); got != 1 {
		t.Errorf("源任务原文 %d 行, want 1 行完好", got)
	}
}

// TestRefineTask_Guards verifies the guard matrix and error kinds returned by
// RefineTask (NotFound vs Conflict) without coupling to exact phrasing.
func TestRefineTask_Guards(t *testing.T) {
	workerFixture(t)
	captureLogs(t)
	seedTagLibrary(t)

	svc := newAISvc()
	defer svc.StopWorker()

	if err := svc.RefineTask(999999); !errors.Is(err, serr.NotFound) {
		t.Errorf("RefineTask(999999) = %v, want serr.NotFound", err)
	}

	queuedFile := seedFile(t, "q.jpg")
	queued := seedTask(t, queuedFile.FileID, ai.TaskQueued)
	if err := svc.RefineTask(queued.TaskID); !errors.Is(err, serr.Conflict) {
		t.Errorf("queued refusal = %v, want serr.Conflict", err)
	}

	staleFile := seedFile(t, "s.jpg")
	stale := seedTask(t, staleFile.FileID, ai.TaskRunning)
	if err := svc.RefineTask(stale.TaskID); !errors.Is(err, serr.Conflict) {
		t.Errorf("stale running refusal = %v, want serr.Conflict", err)
	}

	dryFile := seedFile(t, "d.jpg")
	dry := seedTask(t, dryFile.FileID, ai.TaskDone)
	if err := svc.RefineTask(dry.TaskID); !errors.Is(err, serr.Conflict) {
		t.Errorf("no-raws refusal = %v, want serr.Conflict", err)
	}

	goneFile := seedFile(t, "g.jpg")
	gone := seedRefineTask(t, goneFile.FileID, 999998)
	if err := repoAI.NewRepository(testDB).UpdateTask(gone).SetStatus(ai.TaskDone).Exec(); err != nil {
		t.Fatalf("mark refine task done: %v", err)
	}
	if err := svc.RefineTask(gone.TaskID); !errors.Is(err, serr.Conflict) {
		t.Errorf("gone-source refusal = %v, want serr.Conflict", err)
	}

	offFile := seedFile(t, "off.jpg")
	off := seedTask(t, offFile.FileID, ai.TaskDone)
	seedSourceFrames(t, off.TaskID, offFile.FileID, "第 1 帧的自由原文")
	if err := svc.RefineTask(off.TaskID); !errors.Is(err, serr.Conflict) {
		t.Errorf("endpoint-off refusal = %v, want serr.Conflict", err)
	}

	enableRefine(t)

	busyFile := seedFile(t, "w.jpg")
	older := seedTask(t, busyFile.FileID, ai.TaskDone)
	seedSourceFrames(t, older.TaskID, busyFile.FileID, "第 1 帧的自由原文")
	seedTask(t, busyFile.FileID, ai.TaskQueued)
	if err := svc.RefineTask(older.TaskID); !errors.Is(err, serr.Conflict) {
		t.Errorf("in-flight refusal = %v, want serr.Conflict", err)
	}
	if got := tasksOf(t, busyFile.FileID); len(got) != 2 {
		t.Errorf("w.jpg tasks = %d, want 2", len(got))
	}

	svc.Extractor = fakeExtractor{}
	svc.RefineClient = &scriptedClient{fallback: matchedJSON}
	hold := make(chan struct{})
	release := sync.OnceFunc(func() { close(hold) })
	defer release()
	client := &scriptedClient{fallback: matchedJSON, hold: hold, holdFrom: 0}
	svc.Client = client

	picture := registerMedia(t, "live.jpg", imgtest.EncodeFrame(t, imgtest.TintRed, imgtest.BandBrightness(0b0000_1111)))
	live := seedTask(t, picture.FileID, ai.TaskQueued)
	svc.StartWorker()
	waitFor(t, "任务进到识别里", func() bool { return len(client.recordedWindows()) == 1 })

	if task := newestTask(t, picture.FileID); task.TaskID != live.TaskID || task.Status != ai.TaskRunning {
		t.Fatalf("live task = %+v, want %d running", task, live.TaskID)
	}
	if err := svc.RefineTask(live.TaskID); !errors.Is(err, serr.Conflict) {
		t.Errorf("live refusal = %v, want serr.Conflict", err)
	}
	if got := tasksOf(t, picture.FileID); len(got) != 1 {
		t.Errorf("live.jpg tasks = %d, want 1", len(got))
	}

	release()
	waitFor(t, "在飞任务自己跑完", func() bool { return statusOf(t, picture.FileID) == ai.TaskDone })
	svc.StopWorker()
	if got := countSuggestions(t, picture.FileID, ai.ReviewPending); got != 1 {
		t.Errorf("live task suggestions = %d, want 1", got)
	}
}

// The action half of the entry, mirroring TestRetryTask_OnlyFailed's shape:
// pending is cleared before the new row lands (「最新任务拥有待审集合」), the
// new row is queued and carries the normalized SourceTaskID, and the old row
// plus every reviewed suggestion stay exactly as they were.
func TestRefineTask_ReplacesPendingAndKeepsHistory(t *testing.T) {
	setupTestDB(t)
	enableRefine(t)

	file := seedFile(t, "a.jpg")
	source := seedTask(t, file.FileID, ai.TaskDone)
	seedSourceFrames(t, source.TaskID, file.FileID, "第 1 帧的自由原文", "第 2 帧的自由原文")
	seedSuggestions(t, source.TaskID, file.FileID, ai.ReviewPending, 2)
	seedSuggestions(t, source.TaskID, file.FileID, ai.ReviewApproved, 1)

	svc := newAISvc()
	if err := svc.RefineTask(source.TaskID); err != nil {
		t.Fatalf("RefineTask: %v", err)
	}

	tasks := tasksOf(t, file.FileID)
	if len(tasks) != 2 {
		t.Fatalf("tasks = %d, want 旧 done 行 + 1 条新 queued 行", len(tasks))
	}
	if tasks[0].TaskID != source.TaskID || tasks[0].Status != ai.TaskDone || tasks[0].SourceTaskID != 0 {
		t.Errorf("旧行被改写了: %+v, want 原样保留 (status=%q, SourceTaskID=0)", tasks[0], ai.TaskDone)
	}
	if tasks[1].Status != ai.TaskQueued {
		t.Errorf("新任务 status = %q, want %q", tasks[1].Status, ai.TaskQueued)
	}
	if tasks[1].FileID != file.FileID {
		t.Errorf("新任务 FileID = %d, want %d", tasks[1].FileID, file.FileID)
	}
	if tasks[1].SourceTaskID != source.TaskID {
		t.Errorf("新任务 SourceTaskID = %d, want 源任务 %d", tasks[1].SourceTaskID, source.TaskID)
	}

	if pending := countSuggestions(t, file.FileID, ai.ReviewPending); pending != 0 {
		t.Errorf("pending suggestions = %d, want 0 so refine runs do not pile up", pending)
	}
	if approved := countSuggestions(t, file.FileID, ai.ReviewApproved); approved != 1 {
		t.Errorf("approved suggestions = %d, want the reviewed history kept", approved)
	}
	// 原文属于源任务, 新行名下不复制任何行。
	if got := len(frameOutputsOf(t, tasks[1].TaskID)); got != 0 {
		t.Errorf("新任务名下有 %d 行原文, want 0", got)
	}
}

// Re-refining a refine task points the new row at the original vision task so
// the raws chain stays one hop deep.
func TestRefineTask_NormalizesSourceChain(t *testing.T) {
	setupTestDB(t)
	enableRefine(t)

	file := seedFile(t, "a.jpg")
	vision := seedTask(t, file.FileID, ai.TaskDone)
	seedSourceFrames(t, vision.TaskID, file.FileID, "第 1 帧的自由原文")

	first := seedRefineTask(t, file.FileID, vision.TaskID)
	if err := repoAI.NewRepository(testDB).UpdateTask(first).SetStatus(ai.TaskDone).Exec(); err != nil {
		t.Fatalf("mark first refine task done: %v", err)
	}

	svc := newAISvc()
	if err := svc.RefineTask(first.TaskID); err != nil {
		t.Fatalf("RefineTask on a refine task: %v", err)
	}

	tasks := tasksOf(t, file.FileID)
	if len(tasks) != 3 {
		t.Fatalf("tasks = %d, want vision + first refine + new queued", len(tasks))
	}
	newest := tasks[len(tasks)-1]
	if newest.Status != ai.TaskQueued {
		t.Errorf("newest status = %q, want %q", newest.Status, ai.TaskQueued)
	}
	if newest.SourceTaskID != vision.TaskID {
		t.Errorf("newest SourceTaskID = %d, want 归一化到最初识图任务 %d (不是中间行 %d)",
			newest.SourceTaskID, vision.TaskID, first.TaskID)
	}
	// 被再次整理的那一行同样不许被改写。
	if tasks[1].TaskID != first.TaskID || tasks[1].Status != ai.TaskDone || tasks[1].SourceTaskID != vision.TaskID {
		t.Errorf("中间行被改写了: %+v, want 原样保留 (status=%q, SourceTaskID=%d)",
			tasks[1], ai.TaskDone, vision.TaskID)
	}
}

// The read-decide-write runs under enqueueMu, so a double click cannot land two
// queued rows: the loser waits on the mutex, then its in-flight guard sees the
// winner's row. Without the lock both callers would pass the guard on the same
// snapshot and both insert — the same failure TestEnqueuePaths_ConcurrentCallers
// pins for the batch path.
func TestRefineTask_ConcurrentClicks(t *testing.T) {
	setupTestDB(t)
	enableRefine(t)

	file := seedFile(t, "a.jpg")
	done := seedTask(t, file.FileID, ai.TaskDone)
	seedSourceFrames(t, done.TaskID, file.FileID, "第 1 帧的自由原文")

	svc := newAISvc()
	const clicks = 2
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make([]error, clicks)
	for i := 0; i < clicks; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			errs[i] = svc.RefineTask(done.TaskID)
		}(i)
	}
	close(start)
	wg.Wait()

	succeeded := 0
	for i, err := range errs {
		if err == nil {
			succeeded++
			continue
		}
		t.Logf("click %d refused: %v", i, err)
	}
	if succeeded != 1 {
		t.Fatalf("succeeded clicks = %d, want exactly 1 (errs: %v)", succeeded, errs)
	}

	tasks := tasksOf(t, file.FileID)
	if len(tasks) != 2 {
		t.Fatalf("task rows = %d, want the done row plus exactly one queued row", len(tasks))
	}
	queued := 0
	for _, task := range tasks {
		if task.Status == ai.TaskQueued {
			queued++
		}
	}
	if queued != 1 {
		t.Errorf("queued rows = %d, want 1", queued)
	}
	loser := errs[0]
	if loser == nil {
		loser = errs[1]
	}
	if !errors.Is(loser, serr.Conflict) {
		t.Errorf("loser error = %v, want serr.Conflict", loser)
	}
}
