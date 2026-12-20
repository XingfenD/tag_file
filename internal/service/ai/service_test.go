package ai_test

import (
	"errors"
	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/model"
	repoAI "github.com/XingfenD/tag_file/internal/repository/ai"
	repoFile "github.com/XingfenD/tag_file/internal/repository/file"
	"github.com/XingfenD/tag_file/internal/service/ai"
	categorySvc "github.com/XingfenD/tag_file/internal/service/category"
	configSvc "github.com/XingfenD/tag_file/internal/service/config"
	fileSvc "github.com/XingfenD/tag_file/internal/service/file"
	"github.com/XingfenD/tag_file/internal/service/serr"
	tagSvc "github.com/XingfenD/tag_file/internal/service/tag"
	"github.com/XingfenD/tag_file/internal/testdb"
	"github.com/XingfenD/tag_file/pkg/imghash/imgtest"
	"gorm.io/gorm"
	"image"
	"mime"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

var dbs testdb.Fixture[*gorm.DB]

func setupTestDB(t *testing.T) {
	t.Helper()
	dbs.Put(t, testdb.New(t))
}

func dbOf(t *testing.T) *gorm.DB {
	t.Helper()
	return dbs.Get(t, "no fixture database for this test; call setupTestDB first")
}

// newConfigSvc and friends expose single services of the production graph;
// each builds a fresh app.App over the fixture database, mirroring how the
// binaries wire themselves.
func newConfigSvc(t *testing.T) *configSvc.Service { return app.New(dbOf(t)).Config }

func newCategorySvc(t *testing.T) *categorySvc.Service { return app.New(dbOf(t)).Category }

func newTagSvc(t *testing.T) *tagSvc.Service { return app.New(dbOf(t)).Tag }

func newFileSvc(t *testing.T) *fileSvc.Service { return app.New(dbOf(t)).File }

func newAISvc(t *testing.T) *ai.Service { return app.New(dbOf(t)).AI }

// listTagsOf lists one category's tags by id; an empty name means every category.
func listTagsOf(t *testing.T, categoryName string) ([]tagSvc.TagWithPath, int64, error) {
	t.Helper()
	if categoryName == "" {
		return newTagSvc(t).ListTagsByCategoryID(0, 0, 0)
	}
	category, err := newCategorySvc(t).FindByName(categoryName)
	if err != nil {
		t.Fatalf("find category %s: %v", categoryName, err)
	}
	if category == nil {
		t.Fatalf("category %s not found", categoryName)
	}
	return newTagSvc(t).ListTagsByCategoryID(category.CategoryID, 0, 0)
}

func seedFile(t *testing.T, path string) *model.File {
	t.Helper()
	f, err := repoFile.NewRepository(dbOf(t)).Create().
		SetPath(path).
		SetName(filepath.Base(path)).
		SetType(mime.TypeByExtension(filepath.Ext(path))).
		Exec()
	if err != nil {
		t.Fatalf("seed file: %v", err)
	}
	return f
}

func TestApprove_BatchIsolatesInternalFailure(t *testing.T) {
	setupTestDB(t)
	logs := captureLogs(t)
	if _, err := newCategorySvc(t).AddCategory("服饰", ""); err != nil {
		t.Fatalf("seed category: %v", err)
	}
	okFile := seedFile(t, "clothes/ok.jpg")
	badFile := seedFile(t, "clothes/bad.jpg")
	okID := seedSuggestion(t, okFile.FileID, "服饰", "好", "白色")
	badID := seedSuggestion(t, badFile.FileID, "服饰", "坏", "黑色")

	const internal = "injected batch failure"
	if err := dbOf(t).Callback().Update().Before("gorm:update").Register("test:fail_bad_suggestion_update", func(tx *gorm.DB) {
		if tx.Statement.Table != "ai_suggestions" {
			return
		}
		if m, ok := tx.Statement.Model.(*model.AISuggestion); ok && m.SuggestionID == badID {
			tx.AddError(errors.New(internal))
		}
	}); err != nil {
		t.Fatalf("register callback: %v", err)
	}

	n, failures, err := newAISvc(t).Approve([]uint{okID, badID})
	if err != nil {
		t.Fatalf("Approve returned batch error: %v", err)
	}
	if n != 1 || len(failures) != 1 {
		t.Fatalf("Approve = (%d, %v, nil), want 1 approved and 1 failure", n, failures)
	}
	if failures[0].ID != badID || failures[0].Code != ai.FailFailed || failures[0].Msg != serr.InternalMessage {
		t.Fatalf("failure = %+v, want id %d code %q generic msg", failures[0], badID, ai.FailFailed)
	}
	if len(logs.containing(internal)) == 0 {
		t.Error("internal error detail must be logged server-side")
	}

	if got := suggestionOf(t, okID); got.ReviewStatus != ai.ReviewApproved || got.ApprovedTagID == nil {
		t.Fatalf("successful row = %+v, want approved with a tag", got)
	}
	if got := suggestionOf(t, badID); got.ReviewStatus != ai.ReviewPending || got.ApprovedTagID != nil {
		t.Fatalf("failed row = %+v, want pending after rollback", got)
	}
	if assoc := fileTagState(t, okFile.FilePath, okFile.FileID); len(assoc) != 1 {
		t.Fatalf("successful file associations = %v, want 1", assoc)
	}
	if assoc := fileTagState(t, badFile.FilePath, badFile.FileID); len(assoc) != 0 {
		t.Fatalf("failed file associations = %v, want 0 after rollback", assoc)
	}
	if names := libraryNames(t, "服饰"); len(names) != 1 || names[0] != "好" {
		t.Fatalf("library tags = %v, want only 好", names)
	}
}

func TestDeleteTask_RemovesTaskAndItsPendingOnly(t *testing.T) {
	setupTestDB(t)
	file := seedFile(t, "a.mp4")
	failed := seedTask(t, file.FileID, ai.TaskFailed)
	seedSuggestions(t, failed.TaskID, file.FileID, ai.ReviewPending, 2)
	seedSuggestions(t, failed.TaskID, file.FileID, ai.ReviewApproved, 1)
	other := seedTask(t, file.FileID, ai.TaskDone)
	seedSuggestions(t, other.TaskID, file.FileID, ai.ReviewPending, 1)

	svc := newAISvc(t)
	changes, cancel := svc.SubscribeChange()
	defer cancel()
	if err := svc.DeleteTask(failed.TaskID); err != nil {
		t.Fatalf("DeleteTask: %v", err)
	}

	tasks := tasksOf(t, file.FileID)
	if len(tasks) != 1 || tasks[0].TaskID != other.TaskID {
		t.Fatalf("剩余任务 = %+v, want 只剩 %d", tasks, other.TaskID)
	}
	if got := countSuggestions(t, file.FileID, ai.ReviewPending); got != 1 {
		t.Errorf("待审建议 = %d, want 1 (别的任务的待审不该被牵连)", got)
	}
	if got := countSuggestions(t, file.FileID, ai.ReviewApproved); got != 1 {
		t.Errorf("已通过建议 = %d, want 1 (审核历史要保留)", got)
	}
	select {
	case <-changes:
	case <-time.After(2 * time.Second):
		t.Error("删除后没有收到 change 推送")
	}
}

func TestDeleteTask_QueuedAndStaleRunning(t *testing.T) {
	setupTestDB(t)
	file := seedFile(t, "a.mp4")
	queued := seedTask(t, file.FileID, ai.TaskQueued)
	stalled := seedTask(t, file.FileID, ai.TaskRunning)

	svc := newAISvc(t)
	if err := svc.DeleteTask(queued.TaskID); err != nil {
		t.Fatalf("删除排队任务: %v", err)
	}
	if err := svc.DeleteTask(stalled.TaskID); err != nil {
		t.Fatalf("删除无人认领的 running 任务: %v", err)
	}
	if got := tasksOf(t, file.FileID); len(got) != 0 {
		t.Errorf("剩余任务 = %d, want 0", len(got))
	}
}

func TestDeleteTask_Unknown(t *testing.T) {
	setupTestDB(t)
	if err := newAISvc(t).DeleteTask(999); !errors.Is(err, serr.NotFound) {
		t.Fatalf("DeleteTask(999) = %v, want serr.NotFound", err)
	}
}

func TestDeleteTask_RefusesLiveRunningTask(t *testing.T) {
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
	if err := svc.DeleteTask(task.TaskID); !errors.Is(err, serr.Conflict) {
		t.Fatalf("删除在飞任务 = %v, want serr.Conflict", err)
	}
	if got := tasksOf(t, picture.FileID); len(got) != 1 {
		t.Errorf("任务数 = %d, want 1 (拒绝不该删行)", len(got))
	}

	release()
	waitFor(t, "在飞任务自己跑完", func() bool { return statusOf(t, picture.FileID) == ai.TaskDone })
	svc.StopWorker()
	if err := svc.DeleteTask(task.TaskID); err != nil {
		t.Fatalf("跑完后删除: %v", err)
	}
	if got := countSuggestions(t, picture.FileID, ai.ReviewPending); got != 0 {
		t.Errorf("删除后待审建议 = %d, want 0 (随任务一并清理)", got)
	}
}

// TestFilterSimilarFrames_WrapsDecodeFailure pins the adapter's only job:
// pkg/imghash reports a neutral FrameError, and the service layer rewords it
// around the 1-based frame index while keeping the decode cause reachable.
func TestFilterSimilarFrames_WrapsDecodeFailure(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "frame-a.jpg")
	bad := filepath.Join(dir, "frame-b.jpg")
	if err := os.WriteFile(good, imgtest.EncodeFrame(t, imgtest.TintRed, imgtest.BandBrightness(0b0000_1111)), 0o644); err != nil {
		t.Fatalf("write frame: %v", err)
	}
	if err := os.WriteFile(bad, []byte("not an image"), 0o644); err != nil {
		t.Fatalf("write frame: %v", err)
	}

	got, err := ai.FilterSimilarFrames([]string{good, bad}, 10, 10)
	if err == nil {
		t.Fatalf("undecodable frame kept %d frames with no error, want an error", len(got))
	}
	if got != nil {
		t.Errorf("frames = %d, want nil next to an error", len(got))
	}
	if !errors.Is(err, image.ErrFormat) {
		t.Errorf("error %q 未保留底层解码失败 (image.ErrFormat)", err)
	}
}

func TestFileStatuses_AllTransitions(t *testing.T) {
	setupTestDB(t)

	neverRun := seedFile(t, "a.jpg")

	queued := seedFile(t, "b.jpg")
	seedTask(t, queued.FileID, ai.TaskQueued)

	running := seedFile(t, "c.jpg")
	seedTask(t, running.FileID, ai.TaskRunning)

	failed := seedFile(t, "d.jpg")
	seedTask(t, failed.FileID, ai.TaskFailed)

	pendingReview := seedFile(t, "e.jpg")
	pendingTask := seedTask(t, pendingReview.FileID, ai.TaskDone)
	seedSuggestions(t, pendingTask.TaskID, pendingReview.FileID, ai.ReviewPending, 1)

	approved := seedFile(t, "f.jpg")
	approvedTask := seedTask(t, approved.FileID, ai.TaskDone)
	// Nothing of this finished run is left to review: every proposal got a
	// terminal review status.
	seedSuggestions(t, approvedTask.TaskID, approved.FileID, ai.ReviewRejected, 2)

	got, err := newAISvc(t).FileStatuses([]uint{
		neverRun.FileID, queued.FileID, running.FileID,
		failed.FileID, pendingReview.FileID, approved.FileID,
	})
	if err != nil {
		t.Fatalf("FileStatuses: %v", err)
	}

	want := map[uint]string{
		queued.FileID:        ai.AIStatusRunning,
		running.FileID:       ai.AIStatusRunning,
		failed.FileID:        ai.AIStatusFailed,
		pendingReview.FileID: ai.AIStatusPending,
		approved.FileID:      ai.AIStatusApproved,
	}
	if len(got) != len(want) {
		t.Fatalf("FileStatuses returned %+v, want exactly the %d entries %v", got, len(want), want)
	}
	for fileID, wantStatus := range want {
		if got[fileID] != wantStatus {
			t.Errorf("file %d status = %q, want %q", fileID, got[fileID], wantStatus)
		}
	}
	// A file that was never submitted stays out of the map; the front end reads
	// that absence as 未识别.
	if _, ok := got[neverRun.FileID]; ok {
		t.Errorf("file %d with no task must be absent from the map, got %q", neverRun.FileID, got[neverRun.FileID])
	}
}

func TestFileStatuses_LatestTaskWins(t *testing.T) {
	setupTestDB(t)

	// 1. a queued task that has since finished: keying on the oldest row of the
	// history would still report it as in flight.
	finished := seedFile(t, "b.jpg")
	seedTask(t, finished.FileID, ai.TaskQueued)
	seedTask(t, finished.FileID, ai.TaskDone)

	// 2. a file that was recognised and then re-recognised into a failure.
	broke := seedFile(t, "c.jpg")
	seedTask(t, broke.FileID, ai.TaskDone)
	seedTask(t, broke.FileID, ai.TaskFailed)

	// 3. a successful run whose answer exceeded the per-task cap: the pipeline keeps
	// the task done and records the loss in the error column, so a non-empty
	// error says nothing about the status.
	truncated := seedFile(t, "d.jpg")
	capped := seedTask(t, truncated.FileID, ai.TaskDone)
	if err := repoAI.NewRepository(dbOf(t)).UpdateTask(capped).
		SetError("truncated").Exec(); err != nil {
		t.Fatalf("record truncation: %v", err)
	}
	seedSuggestions(t, capped.TaskID, truncated.FileID, ai.ReviewPending, 3)

	got, err := newAISvc(t).FileStatuses([]uint{
		finished.FileID, broke.FileID, truncated.FileID,
	})
	if err != nil {
		t.Fatalf("FileStatuses: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("FileStatuses returned %+v, want one entry per file", got)
	}

	want := map[uint]string{
		finished.FileID:  ai.AIStatusApproved,
		broke.FileID:     ai.AIStatusFailed,
		truncated.FileID: ai.AIStatusPending,
	}
	for fileID, wantStatus := range want {
		if got[fileID] != wantStatus {
			t.Errorf("file %d status = %q, want %q", fileID, got[fileID], wantStatus)
		}
	}
}

// An empty batch answers an empty map rather than nil, so the WebUI JSON
// marshals {} instead of null.
func TestFileStatus_EmptyFileID(t *testing.T) {
	setupTestDB(t)

	for _, ids := range [][]uint{nil, {}} {
		empty, err := newAISvc(t).FileStatuses(ids)
		if err != nil {
			t.Fatalf("FileStatuses(%v): %v", ids, err)
		}
		if empty == nil {
			t.Errorf("FileStatuses(%v) = nil map, want an empty one", ids)
		}
		if len(empty) != 0 {
			t.Errorf("FileStatuses(%v) = %+v, want no entries", ids, empty)
		}
	}
}

// FileStatuses returns one label per requested file; rows of files that were
// not asked about must never leak into the result.
func TestFileStatuses_ScopedToRequestedFiles(t *testing.T) {
	setupTestDB(t)

	requested := seedFile(t, "requested.jpg")
	requestedTask := seedTask(t, requested.FileID, ai.TaskDone)
	seedSuggestions(t, requestedTask.TaskID, requested.FileID, ai.ReviewPending, 1)

	other := seedFile(t, "other.jpg")
	seedTask(t, other.FileID, ai.TaskDone)

	got, err := newAISvc(t).FileStatuses([]uint{requested.FileID})
	if err != nil {
		t.Fatalf("FileStatuses: %v", err)
	}
	if len(got) != 1 || got[requested.FileID] != ai.AIStatusPending {
		t.Fatalf("FileStatuses = %+v, want only file %d pending", got, requested.FileID)
	}
	if _, ok := got[other.FileID]; ok {
		t.Errorf("FileStatuses returned an unrequested file: %+v", got)
	}

}
