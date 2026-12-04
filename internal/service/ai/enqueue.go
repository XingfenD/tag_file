package ai

import (
	"fmt"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/serr"
	"gorm.io/gorm"
)

// Skip codes are the stable machine-readable half of the `skipped` wire
// contract; Reason stays human wording and may change.
const (
	SkipUnsupported  = "unsupported"
	SkipUnregistered = "unregistered"
	SkipQueued       = "queued"
	SkipPending      = "pending"
	SkipDone         = "done"
)

// SkippedFile is one rejected enqueue request and the user-facing reason for it.
//
// The json tags are the wire contract of `skipped` on POST /api/ai/tasks: the
// HTTP handler marshals this struct as it is, and every other key that endpoint
// emits is snake_case, so the tags live here rather than in a webui-local mirror
// type. Renaming a field here renames
// the JSON key.
type SkippedFile struct {
	Path   string `json:"path"`
	Code   string `json:"code"`
	Reason string `json:"reason"`
}

// EnqueueResult reports one batch. Queued holds the ids of the newly created
// tasks, in request order, so a caller can poll them right away.
type EnqueueResult struct {
	Queued  []uint
	Skipped []SkippedFile
}

// candidate is one enqueue request: the path shown to the user plus the id of
// the file row it resolves to (0 when the path is not registered).
type candidate struct {
	path   string
	fileID uint
}

// EnqueuePaths submits an explicit list of paths.
func (s *Service) EnqueuePaths(paths []string, force bool) (*EnqueueResult, error) {
	index, err := s.fileSvc.FindIDsByPaths(paths)
	if err != nil {
		return nil, fmt.Errorf("查询文件失败: %w", err)
	}
	items := make([]candidate, 0, len(paths))
	for _, path := range paths {
		items = append(items, candidate{path: path, fileID: index[path]})
	}
	return s.enqueue(items, force)
}

// EnqueueDir submits the registered media files under one directory;
// recursive=false takes only its direct children.
func (s *Service) EnqueueDir(dir string, recursive bool, force bool) (*EnqueueResult, error) {
	files, err := s.fileSvc.ListPathsUnder(dir, recursive)
	if err != nil {
		return nil, fmt.Errorf("查询文件失败: %w", err)
	}
	items := make([]candidate, 0, len(files))
	for _, f := range files {
		items = append(items, candidate{path: f.FilePath, fileID: f.FileID})
	}
	return s.enqueue(items, force)
}

// RetryTask re-queues a failed task. A "running" task is retryable too, but only
// when no live recognition owns it, which the database cannot show and Service's
// in-process marker can. The old row is never rewritten: a new queued task is
// created so the error stays visible in the history. A file that already has a
// newer queued or running task gets nothing at all. Its pending suggestions are
// cleared first, because a fresh run would otherwise pile a second copy of the
// proposals on top of the ones nobody has reviewed yet.
func (s *Service) RetryTask(taskID uint) error {
	err := s.withTask(taskID, func(task *model.AITask) error {
		switch task.Status {
		case TaskFailed:
		case TaskRunning:
			// A running row says two contradictory things and only one of them can be
			// told apart here: the worker is recognising this file right now, or a
			// previous process's goroutine died with the process (or the failure write
			// that was going to say so failed too). In the first case re-queuing costs a
			// second model run for one file and deletes the proposals the live run is
			// about to write; in the second the row is a lie with no control left for the
			// reviewer, because a row nobody owns is never claimed again — claims take
			// "queued" and the restart sweep only runs at StartWorker.
			if s.liveTask() == task.TaskID {
				return serr.Conflictf("识别任务 %d 正在执行中, 请等待它结束", task.TaskID)
			}
		default:
			return serr.Conflictf("仅失败或中断的任务可重试,当前状态 '%s'", task.Status)
		}
		// The old row is never rewritten, so without this guard a second click
		// would queue the same file again while the first retry is still waiting
		// for the worker.
		inFlight, err := s.inFlightTask(task.FileID, task.TaskID)
		if err != nil {
			return err
		}
		if inFlight != nil {
			return serr.Conflictf("该文件已有进行中的识别任务 %d,请勿重复提交", inFlight.TaskID)
		}
		// 清理待审与建新任务必须同生同死: 只清不建会让待审列表凭空少一批。
		_, err = s.queueTaskClearingPending(task.FileID, 0)
		return err
	})
	if err != nil {
		return err
	}
	s.w.wakeBus.Publish()
	s.notifyChange()
	return nil
}

// enqueue applies the gate to a batch of candidates. It only creates queued
// task rows and, when force re-queues a finished or failed file, clears that
// file's stale pending suggestions first: no tag is created or attached and
// File.TagDone is never touched here.
//
// The two snapshots below are read once for the whole batch, so N paths cost
// two queries rather than 2N. Both snapshots and every insert happen under
// s.enqueueMu (see service.go): the gate is a read-then-write with no database
// guard behind it, so without the lock two overlapping batches could each
// snapshot "no previous task" for the same never-recognised file and both queue
// it.
func (s *Service) enqueue(items []candidate, force bool) (*EnqueueResult, error) {
	s.enqueueMu.Lock()
	defer s.enqueueMu.Unlock()

	pending, err := s.aiRepo.CountPendingByFile()
	if err != nil {
		return nil, fmt.Errorf("统计待审建议失败: %w", err)
	}
	latest, err := s.latestTasks()
	if err != nil {
		return nil, err
	}

	result := &EnqueueResult{Queued: []uint{}, Skipped: []SkippedFile{}}
	for _, item := range items {
		if _, ok := IsMediaFile(item.path); !ok {
			result.Skipped = append(result.Skipped, SkippedFile{item.path, SkipUnsupported, "不支持的文件类型"})
			continue
		}
		if item.fileID == 0 {
			result.Skipped = append(result.Skipped, SkippedFile{item.path, SkipUnregistered, "未注册,请先 scan"})
			continue
		}

		if force {
			// Force means "recognise this finished or failed file again", so an
			// in-flight newest task is answered with the same skip as in the
			// normal mode and nothing at all is mutated: a second queued row
			// would cost a second model call and a second set of pending
			// suggestions, and clearing the existing ones
			// without replacing them would only lose work.
			if task := latest[item.fileID]; task != nil && (task.Status == TaskQueued || task.Status == TaskRunning) {
				result.Skipped = append(result.Skipped, SkippedFile{item.path, SkipQueued, "已在队列中"})
				continue
			}
		} else {
			// A pending proposal is the more specific complaint, so it answers
			// before the status of the task that produced it.
			if pending[item.fileID] > 0 {
				result.Skipped = append(result.Skipped, SkippedFile{item.path, SkipPending, "已有待审建议"})
				continue
			}
			switch task := latest[item.fileID]; {
			case task == nil:
			case task.Status == TaskDone:
				result.Skipped = append(result.Skipped, SkippedFile{item.path, SkipDone, "已完成识别"})
				continue
			case task.Status == TaskQueued || task.Status == TaskRunning:
				result.Skipped = append(result.Skipped, SkippedFile{item.path, SkipQueued, "已在队列中"})
				continue
			}
		}

		task := &model.AITask{FileID: item.fileID, Status: TaskQueued}
		if force {
			// The proposal clear and its replacement task commit together.
			var err error
			if task, err = s.queueTaskClearingPending(item.fileID, 0); err != nil {
				return nil, err
			}
		} else if err := s.aiRepo.CreateTask(task); err != nil {
			return nil, fmt.Errorf("创建识别任务失败: %w", err)
		}
		result.Queued = append(result.Queued, task.TaskID)

		// Keep the snapshot honest about what was just written, so a path
		// listed twice in one batch is reported as already queued instead of
		// getting a second task, with force as well as without it.
		latest[item.fileID] = task
	}
	if len(result.Queued) > 0 {
		// One poke for the whole batch: the worker re-reads the queue and finds
		// every row this call just created.
		s.w.wakeBus.Publish()
		s.notifyChange()
	}
	return result, nil
}

// queueTaskClearingPending inserts one queued task for fileID and clears that
// file's unreviewed proposals in the same transaction: a clear that landed
// without its replacement task would silently drop the pending set. A zero
// sourceTaskID means a normal vision run rather than a stage-two rerun.
func (s *Service) queueTaskClearingPending(fileID, sourceTaskID uint) (*model.AITask, error) {
	task := &model.AITask{FileID: fileID, Status: TaskQueued, SourceTaskID: sourceTaskID}
	err := s.aiRepo.Transaction(func(tx *gorm.DB) error {
		repo := s.aiRepo.WithTx(tx)
		if _, err := repo.DeletePendingByFile(fileID); err != nil {
			return fmt.Errorf("清理待审建议失败: %w", err)
		}
		if err := repo.CreateTask(task); err != nil {
			return fmt.Errorf("创建识别任务失败: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return task, nil
}

// latestTasks reads the newest task per file; the grouping is the database's
// job so a batch does not pull the whole task history.
func (s *Service) latestTasks() (map[uint]*model.AITask, error) {
	tasks, err := s.aiRepo.LatestTaskPerFile()
	if err != nil {
		return nil, fmt.Errorf("查询识别任务失败: %w", err)
	}
	latest := make(map[uint]*model.AITask, len(tasks))
	for i := range tasks {
		latest[tasks[i].FileID] = &tasks[i]
	}
	return latest, nil
}

// inFlightTask returns the newest queued or running task of one file that is
// newer than sinceID, or nil when the file has nothing in flight. RetryTask
// needs this per file, so it goes through the by-file builder instead of the
// whole-table read the batch path uses.
func (s *Service) inFlightTask(fileID, sinceID uint) (*model.AITask, error) {
	task, err := s.aiRepo.NewestInFlightTask(fileID, sinceID)
	if err != nil {
		return nil, fmt.Errorf("查询识别任务失败: %w", err)
	}
	return task, nil
}
