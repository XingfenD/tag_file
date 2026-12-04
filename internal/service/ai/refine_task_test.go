package ai_test

import (
	"errors"
	"sync"
	"testing"

	repoAI "github.com/XingfenD/tag_file/internal/repository/ai"
	"github.com/XingfenD/tag_file/internal/service/ai"
	"github.com/XingfenD/tag_file/internal/service/serr"
)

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

	picture := registerMedia(t, "live.jpg", encodeFrame(t, tintRed, bandBrightness(0b0000_1111)))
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
