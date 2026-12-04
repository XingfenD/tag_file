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

// SkippedFile 是 POST /api/ai/tasks 的 skipped 数组条目：json 标签即线协议（该端点
// 其余键皆为 snake_case，故标签设在此处而非 webui 镜像类型），改字段名即改键名。
type SkippedFile struct {
	Path   string `json:"path"`
	Code   string `json:"code"`
	Reason string `json:"reason"`
}

// Queued holds the ids of the newly created tasks, in request order, so a caller
// can poll them right away.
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

// RetryTask 重新入队失败任务。running 行只在无在飞识别时可重试（库里看不出来，靠
// 进程内标记，见下）；旧行不改写——新建 queued 行让错误留在历史里。已有更新的
// queued/running 任务则整条拒绝；先清待审建议，避免新一轮答案叠加。
func (s *Service) RetryTask(taskID uint) error {
	err := s.withTask(taskID, func(task *model.AITask) error {
		switch task.Status {
		case TaskFailed:
		case TaskRunning:
			// running 行有两种数据库里无法区分的可能：本进程正在识别，或前进程连协程一起死了。
			// 前者重发会多烧一次模型并删掉即将写入的建议；后者是没人认领的僵尸行（claim 只拿
			// queued，清扫只在 StartWorker 跑），必须放行重发。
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

// enqueue 对候选批执行入队门：只建 queued 行；force 重发先清该文件过期待审建议，
// 不建标签、不动 TagDone。两个快照整批只读一次（N 条路径 2 次查询），快照与插入
// 都在 s.enqueueMu 下——门后没有数据库约束（见 service.go）。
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
			// force 意为“再次识别已完成/失败的文件”：最新任务仍在飞行时按普通模式同样 skip、
			// 零改动——多插 queued 行会多一次模型调用和一批建议，只清旧的不补是新损失。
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
