package ai_test

import (
	"errors"
	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/model"
	repoAI "github.com/XingfenD/tag_file/internal/repository/ai"
	repoConfig "github.com/XingfenD/tag_file/internal/repository/config"
	repoFile "github.com/XingfenD/tag_file/internal/repository/file"
	"github.com/XingfenD/tag_file/internal/service/ai"
	categorySvc "github.com/XingfenD/tag_file/internal/service/category"
	configSvc "github.com/XingfenD/tag_file/internal/service/config"
	fileSvc "github.com/XingfenD/tag_file/internal/service/file"
	"github.com/XingfenD/tag_file/internal/service/serr"
	tagSvc "github.com/XingfenD/tag_file/internal/service/tag"
	"github.com/XingfenD/tag_file/internal/testdb"
	"github.com/XingfenD/tag_file/pkg/configschema"
	"github.com/XingfenD/tag_file/pkg/imghash/imgtest"
	"gorm.io/gorm"
	"image"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// setupTestDB registers a fresh database for the current test, and dbOf reads
// it back by walking the subtest name toward its nearest ancestor fixture.
// Helpers that only carry *testing.T reach the live handle this way instead of
// threading a second parameter through every call, and no test can see another
// test's handle.
var dbs sync.Map // test name -> *gorm.DB

func setupTestDB(t *testing.T) {
	t.Helper()
	db := testdb.New(t)
	dbs.Store(t.Name(), db)
	t.Cleanup(func() { dbs.Delete(t.Name()) })
}

func dbOf(t *testing.T) *gorm.DB {
	t.Helper()
	for name := t.Name(); name != ""; {
		if v, ok := dbs.Load(name); ok {
			return v.(*gorm.DB)
		}
		if i := strings.LastIndex(name, "/"); i >= 0 {
			name = name[:i]
		} else {
			break
		}
	}
	t.Fatal("no fixture database for this test; call setupTestDB first")
	return nil
}

// newConfigSvc and friends expose single services of the production graph;
// each builds a fresh app.App over the fixture database, mirroring how the
// binaries wire themselves.
func newConfigSvc(t *testing.T) *configSvc.Service { return app.New(dbOf(t)).Config }

func newCategorySvc(t *testing.T) *categorySvc.Service { return app.New(dbOf(t)).Category }

func newTagSvc(t *testing.T) *tagSvc.Service { return app.New(dbOf(t)).Tag }

func newFileSvc(t *testing.T) *fileSvc.Service { return app.New(dbOf(t)).File }

func newAISvc(t *testing.T) *ai.Service { return app.New(dbOf(t)).AI }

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

func TestAIModels_Migrate(t *testing.T) {
	setupTestDB(t)
	m := dbOf(t).Migrator()
	if !m.HasTable(&model.AITask{}) || !m.HasTable(&model.AISuggestion{}) {
		t.Fatal("expected ai_tasks and ai_suggestions tables")
	}
}

// An approval is one unit: the tag, its association (with the counter it moves)
// and the review row commit together. A failed review write must not leave a
// real association behind a still-pending suggestion.
func TestApproveRollsBackAssociationWhenReviewWriteFails(t *testing.T) {
	setupTestDB(t)
	captureLogs(t)

	f := seedFile(t, "clothes/shirt.jpg")
	if _, err := newCategorySvc(t).AddCategory("服饰", ""); err != nil {
		t.Fatalf("seed category: %v", err)
	}
	id := seedSuggestion(t, f.FileID, "服饰", "衬衫", "白色")

	if err := dbOf(t).Callback().Update().Before("gorm:update").Register("test:fail_suggestions", func(tx *gorm.DB) {
		if tx.Statement.Table == "ai_suggestions" {
			tx.AddError(errors.New("injected suggestion update failure"))
		}
	}); err != nil {
		t.Fatalf("register callback: %v", err)
	}

	n, failures, err := newAISvc(t).Approve([]uint{id})
	if err != nil {
		t.Fatalf("Approve returned a batch error: %v", err)
	}
	if n != 0 || len(failures) != 1 || failures[0].ID != id {
		t.Fatalf("Approve = (%d, %v), want the one id reported as a failure", n, failures)
	}

	if got := suggestionOf(t, id); got.ReviewStatus != ai.ReviewPending {
		t.Errorf("review_status = %q, want %q after rollback", got.ReviewStatus, ai.ReviewPending)
	}
	var assoc int64
	if err := dbOf(t).Model(&model.TagGroupTag{}).Where("file_id = ?", f.FileID).Count(&assoc).Error; err != nil {
		t.Fatalf("count associations: %v", err)
	}
	if assoc != 0 {
		t.Errorf("association rows = %d after rollback, want 0", assoc)
	}
	var tags int64
	if err := dbOf(t).Model(&model.Tag{}).Where("tag_name = ?", "衬衫").Count(&tags).Error; err != nil {
		t.Fatalf("count tags: %v", err)
	}
	if tags != 0 {
		t.Errorf("tag created for a rolled-back approval: %d rows", tags)
	}

	got, err := newFileSvc(t).FindByID(f.FileID)
	if err != nil || got == nil {
		t.Fatalf("find file: %v", err)
	}
	if got.TagCnt != 0 {
		t.Errorf("TagCnt = %d after rollback, want 0", got.TagCnt)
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

// 条件删除的并发保护：读到的状态在落删前被 worker 抢走（queued→running），
// 删除必须落空而不是把在飞任务的行抽走。
func TestDeleteTask_StatusChangedRefused(t *testing.T) {
	setupTestDB(t)
	file := seedFile(t, "a.mp4")
	task := seedTask(t, file.FileID, ai.TaskQueued)

	repo := repoAI.NewRepository(dbOf(t))
	claimed, err := repo.ClaimNextQueued()
	if err != nil || claimed == nil || claimed.TaskID != task.TaskID {
		t.Fatalf("claim = %+v, %v", claimed, err)
	}
	affected, err := repo.DeleteTask(task.TaskID, ai.TaskQueued)
	if err != nil {
		t.Fatalf("条件删除: %v", err)
	}
	if affected != 0 {
		t.Fatalf("按过期状态删除影响 %d 行, want 0", affected)
	}
	if got := tasksOf(t, file.FileID); len(got) != 1 {
		t.Errorf("任务数 = %d, want 1 (条件落空不该删行)", len(got))
	}
}

func TestDeleteTask_RefusesLiveRunningTask(t *testing.T) {
	workerFixture(t)
	captureLogs(t)
	seedTagLibrary(t)

	svc := newAISvc(t)
	defer svc.StopWorker()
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
	path := filepath.Join(t.TempDir(), "frame_0000.jpg")
	if err := os.WriteFile(path, []byte("not an image"), 0o644); err != nil {
		t.Fatalf("write frame: %v", err)
	}

	got, err := ai.FilterSimilarFrames([]string{path}, 10, 10)
	if err == nil {
		t.Fatalf("undecodable frame kept %d frames with no error, want an error", len(got))
	}
	if got != nil {
		t.Errorf("frames = %d, want nil next to an error", len(got))
	}
	if !errors.Is(err, image.ErrFormat) {
		t.Errorf("error %q 未保留底层解码失败 (image.ErrFormat)", err)
	}
	// 帧序号以 1-based 出现在文案里, 任务日志才能指向坏帧。
	if !strings.Contains(err.Error(), "1") {
		t.Errorf("error %q 未点名第 1 帧", err)
	}
}

// migrationFrameIntervalFixedPoint is the data_migrations ID recorded when the
// ai_frame_interval fixed-point data migration has been applied.
const migrationFrameIntervalFixedPoint = "ai_frame_interval_fixedpoint_v1"

func writeMigConfigRow(t *testing.T, db *gorm.DB, name, value string) {
	t.Helper()
	if err := db.Create(&model.Config{ConfigName: name, ConfigValue: value}).Error; err != nil {
		t.Fatalf("write config %s: %v", name, err)
	}
}

func readMigConfigValue(t *testing.T, db *gorm.DB, name string) string {
	t.Helper()
	var cfg model.Config
	if err := db.Where("config_name = ?", name).First(&cfg).Error; err != nil {
		t.Fatalf("read config %s: %v", name, err)
	}
	return cfg.ConfigValue
}

// migrationApplied reports whether the DB marker for id exists.
func migrationApplied(t *testing.T, db *gorm.DB) bool {
	t.Helper()
	var n int64
	if err := db.Model(&model.DataMigration{}).Where("id = ?", migrationFrameIntervalFixedPoint).Count(&n).Error; err != nil {
		t.Fatalf("count migration marker: %v", err)
	}
	return n == 1
}

func migrateFrameInterval(t *testing.T, db *gorm.DB, ledgerPath string) error {
	t.Helper()
	cfgSvc := configSvc.NewService(
		repoConfig.NewRepository(db), configschema.NewRegistry(ai.ConfigBlock()))
	return ai.MigrateFrameIntervalStorage(cfgSvc, ledgerPath)
}

// The ai_frame_interval wire flips from decimal seconds ("1"=1s) to fixed-point
// integer ("10"=1s, Shift=1). Idempotence comes from the data_migrations row,
// committed in the same transaction as the converted value.
func TestMigrateFrameIntervalStorage(t *testing.T) {
	t.Run("legacy 1 becomes 10", func(t *testing.T) {
		db := testdb.New(t)
		writeMigConfigRow(t, db, "ai_frame_interval", "1")

		if err := migrateFrameInterval(t, db, ""); err != nil {
			t.Fatalf("migrate: %v", err)
		}
		if got := readMigConfigValue(t, db, "ai_frame_interval"); got != "10" {
			t.Errorf("ai_frame_interval = %q, want %q", got, "10")
		}
		if !migrationApplied(t, db) {
			t.Error("migration marker missing after conversion")
		}
	})

	t.Run("legacy 0.5 becomes 5", func(t *testing.T) {
		db := testdb.New(t)
		writeMigConfigRow(t, db, "ai_frame_interval", "0.5")

		if err := migrateFrameInterval(t, db, ""); err != nil {
			t.Fatalf("migrate: %v", err)
		}
		if got := readMigConfigValue(t, db, "ai_frame_interval"); got != "5" {
			t.Errorf("ai_frame_interval = %q, want %q", got, "5")
		}
	})

	t.Run("idempotent across reruns", func(t *testing.T) {
		db := testdb.New(t)
		writeMigConfigRow(t, db, "ai_frame_interval", "1")

		for i := 0; i < 2; i++ {
			if err := migrateFrameInterval(t, db, ""); err != nil {
				t.Fatalf("migrate run %d: %v", i+1, err)
			}
		}
		if got := readMigConfigValue(t, db, "ai_frame_interval"); got != "10" {
			t.Errorf("after rerun ai_frame_interval = %q, want %q (no double conversion)", got, "10")
		}
		if !migrationApplied(t, db) {
			t.Error("migration marker missing after reruns")
		}
	})

	t.Run("unparseable value kept as-is", func(t *testing.T) {
		db := testdb.New(t)
		writeMigConfigRow(t, db, "ai_frame_interval", "abc")

		if err := migrateFrameInterval(t, db, ""); err != nil {
			t.Fatalf("migrate: %v", err)
		}
		if got := readMigConfigValue(t, db, "ai_frame_interval"); got != "abc" {
			t.Errorf("ai_frame_interval = %q, want %q (unreadable values are kept)", got, "abc")
		}
		if !migrationApplied(t, db) {
			t.Error("kept-as-is value must still record the marker")
		}
	})

	// ParseFloat accepts these, but the scaled value does not survive int64:
	// NaN/Inf are undefined conversions and 1e308 overflows after scaling.
	for _, raw := range []string{"NaN", "+Inf", "-Inf", "1e308"} {
		t.Run("unscalable "+raw+" kept as-is", func(t *testing.T) {
			db := testdb.New(t)
			writeMigConfigRow(t, db, "ai_frame_interval", raw)

			if err := migrateFrameInterval(t, db, ""); err != nil {
				t.Fatalf("migrate: %v", err)
			}
			if got := readMigConfigValue(t, db, "ai_frame_interval"); got != raw {
				t.Errorf("ai_frame_interval = %q, want %q (non-finite values are kept)", got, raw)
			}
		})
	}

	t.Run("fresh db records the marker and a seeded default survives reruns", func(t *testing.T) {
		db := testdb.New(t)

		if err := migrateFrameInterval(t, db, ""); err != nil {
			t.Fatalf("migrate on fresh db: %v", err)
		}
		if !migrationApplied(t, db) {
			t.Fatalf("fresh db must still record %s, else the next startup re-migrates the seed", migrationFrameIntervalFixedPoint)
		}

		// The seed writes the fixed-point default after the migration ran.
		writeMigConfigRow(t, db, "ai_frame_interval", "10")
		if err := migrateFrameInterval(t, db, ""); err != nil {
			t.Fatalf("second migrate: %v", err)
		}
		if got := readMigConfigValue(t, db, "ai_frame_interval"); got != "10" {
			t.Errorf("seeded ai_frame_interval = %q, want %q (must NOT be re-migrated to 100)", got, "10")
		}
	})

	t.Run("old external ledger already applied only backfills the marker", func(t *testing.T) {
		db := testdb.New(t)
		legacy := filepath.Join(t.TempDir(), "config_migrations")
		if err := os.WriteFile(legacy, []byte(migrationFrameIntervalFixedPoint+"\n"), 0644); err != nil {
			t.Fatalf("write legacy ledger: %v", err)
		}
		writeMigConfigRow(t, db, "ai_frame_interval", "1")

		if err := migrateFrameInterval(t, db, legacy); err != nil {
			t.Fatalf("migrate: %v", err)
		}
		if got := readMigConfigValue(t, db, "ai_frame_interval"); got != "1" {
			t.Errorf("ai_frame_interval = %q, want %q (legacy ledger says applied, no recompute)", got, "1")
		}
		if !migrationApplied(t, db) {
			t.Error("legacy ledger must be backfilled into data_migrations")
		}
	})
}

// One file per row of the derivation table, plus the no-task case: the map is
// what the file tree, the detail panel and the queue page read, so the labels
// and the absences are both part of the contract.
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

// The reduction keeps the task with the largest task id, and only that row's
// Status decides the label. A non-empty error column is not a failure signal:
// the pipeline's successful truncation also leaves text there.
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
		SetError("模型给出了 64 条建议, 超过单任务上限 50 条: 仅写入前 50 条, 丢弃其余 14 条").Exec(); err != nil {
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

// Nothing about an unknown file id is an error: absence is the answer, and it is
// the empty string the caller shows as 未识别.
func TestFileStatus_EmptyFileID(t *testing.T) {
	setupTestDB(t)

	known := seedFile(t, "a.jpg")
	task := seedTask(t, known.FileID, ai.TaskDone)
	seedSuggestions(t, task.TaskID, known.FileID, ai.ReviewPending, 1)

	// An id that has no task is simply absent from the map.
	got, err := newAISvc(t).FileStatuses([]uint{999})
	if err != nil {
		t.Fatalf("FileStatuses for an unregistered file id: %v", err)
	}
	if _, ok := got[999]; ok {
		t.Fatalf("FileStatuses(999) = %q, want no entry", got[999])
	}

	// The same answer through the batch entry point, including for an empty
	// batch: an id that has no task is not in the map.
	for _, ids := range [][]uint{nil, {}} {
		empty, err := newAISvc(t).FileStatuses(ids)
		if err != nil {
			t.Fatalf("FileStatuses(%v): %v", ids, err)
		}
		// Non-nil and empty, so the WebUI JSON marshals {} rather than null.
		if empty == nil {
			t.Errorf("FileStatuses(%v) = nil map, want an empty one", ids)
		}
		if len(empty) != 0 {
			t.Errorf("FileStatuses(%v) = %+v, want no entries", ids, empty)
		}
	}

	// A file that does have a task gets its label through the batch entry too.
	single, err := newAISvc(t).FileStatuses([]uint{known.FileID})
	if err != nil {
		t.Fatalf("FileStatuses: %v", err)
	}
	if single[known.FileID] != ai.AIStatusPending {
		t.Fatalf("FileStatuses(%d) = %q, want %q", known.FileID, single[known.FileID], ai.AIStatusPending)
	}
}

// FileStatuses is asked for a page of files at a time; both reads must be
// scoped to those ids instead of scanning every task and suggestion row.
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
