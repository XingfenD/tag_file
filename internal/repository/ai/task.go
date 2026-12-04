package ai

import (
	"errors"

	"github.com/XingfenD/tag_file/internal/model"
	"gorm.io/gorm"
)

// CreateTask inserts one recognition task and backfills TaskID.
func (r *Repository) CreateTask(t *model.AITask) error {
	return r.db.Create(t).Error
}

// FindTask loads a task by primary key; returns (nil, nil) when absent.
func (r *Repository) FindTask(id uint) (*model.AITask, error) {
	var task model.AITask
	err := r.db.First(&task, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &task, nil
}

type TaskListOperation struct {
	repo   *Repository
	status string
	fileID uint
	offset int
	limit  int
}

func (r *Repository) ListTasks() *TaskListOperation {
	return &TaskListOperation{repo: r}
}

func (op *TaskListOperation) ByStatus(status string) *TaskListOperation {
	op.status = status
	return op
}

func (op *TaskListOperation) ByFileID(fileID uint) *TaskListOperation {
	op.fileID = fileID
	return op
}

func (op *TaskListOperation) Offset(n int) *TaskListOperation {
	op.offset = n
	return op
}

func (op *TaskListOperation) Limit(n int) *TaskListOperation {
	op.limit = n
	return op
}

// Exec returns one page of tasks ordered by task_id plus the filtered total.
// Limit(0) means unlimited.
func (op *TaskListOperation) Exec() ([]model.AITask, int64, error) {
	cq := op.repo.db.Model(&model.AITask{})
	if op.status != "" {
		cq = cq.Where("status = ?", op.status)
	}
	if op.fileID > 0 {
		cq = cq.Where("file_id = ?", op.fileID)
	}
	var total int64
	if err := cq.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	q := op.repo.db.Model(&model.AITask{})
	if op.status != "" {
		q = q.Where("status = ?", op.status)
	}
	if op.fileID > 0 {
		q = q.Where("file_id = ?", op.fileID)
	}
	q = q.Order("task_id")
	if op.limit > 0 {
		q = q.Offset(op.offset).Limit(op.limit)
	}
	var tasks []model.AITask
	err := q.Find(&tasks).Error
	return tasks, total, err
}

type TaskUpdateOperation struct {
	repo *Repository
	task *model.AITask
	cols []string
}

func (r *Repository) UpdateTask(task *model.AITask) *TaskUpdateOperation {
	return &TaskUpdateOperation{repo: r, task: task}
}

func (op *TaskUpdateOperation) SetStatus(v string) *TaskUpdateOperation {
	op.cols = append(op.cols, "status")
	op.task.Status = v
	return op
}

func (op *TaskUpdateOperation) SetError(v string) *TaskUpdateOperation {
	op.cols = append(op.cols, "error")
	op.task.Error = v
	return op
}

func (op *TaskUpdateOperation) SetFrameCount(v int) *TaskUpdateOperation {
	op.cols = append(op.cols, "frame_count")
	op.task.FrameCount = v
	return op
}

func (op *TaskUpdateOperation) SetRefineStatus(v string) *TaskUpdateOperation {
	op.cols = append(op.cols, "refine_status")
	op.task.RefineStatus = v
	return op
}

// Exec writes only the columns whose setters were called.
func (op *TaskUpdateOperation) Exec() error {
	if len(op.cols) == 0 {
		return op.repo.db.Save(op.task).Error
	}
	return op.repo.db.Model(op.task).Select(op.cols).Updates(*op.task).Error
}

// DeleteTask removes one task row, its raw frame outputs and its still-pending
// suggestions in a single transaction. The delete is conditional on the status
// the caller read: a queued row the worker claims between that read and this
// write answers 0 rows instead of vanishing under a live run, and then the
// frame outputs stay too — the worker may still be writing them. Approved/
// rejected suggestions are review history and stay. Returns the number of task
// rows deleted (0 or 1).
func (r *Repository) DeleteTask(id uint, status string) (int64, error) {
	var affected int64
	err := r.db.Transaction(func(tx *gorm.DB) error {
		res := tx.Where("task_id = ? AND status = ?", id, status).Delete(&model.AITask{})
		if res.Error != nil {
			return res.Error
		}
		affected = res.RowsAffected
		if affected == 0 {
			return nil
		}
		if err := tx.Where("task_id = ?", id).Delete(&model.AIFrameOutput{}).Error; err != nil {
			return err
		}
		return tx.Where("task_id = ? AND review_status = ?", id, "pending").
			Delete(&model.AISuggestion{}).Error
	})
	if err != nil {
		return 0, err
	}
	return affected, nil
}

// ClaimNextQueued picks the queued task with the smallest task_id and marks it
// running. It returns (nil, nil) only when nothing is queued; a candidate that
// vanished between the select and the conditional update (a concurrent delete)
// is skipped by re-selecting, so the worker does not idle with work still
// queued behind that row.
func (r *Repository) ClaimNextQueued() (*model.AITask, error) {
	for {
		var task model.AITask
		err := r.db.Where("status = ?", "queued").Order("task_id").First(&task).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}

		res := r.db.Model(&model.AITask{}).
			Where("task_id = ? AND status = ?", task.TaskID, "queued").
			Updates(map[string]any{"status": "running", "error": ""})
		if res.Error != nil {
			return nil, res.Error
		}
		if res.RowsAffected == 0 {
			continue
		}

		task.Status = "running"
		task.Error = ""
		return &task, nil
	}
}

// NewestInFlightTask returns the newest queued or running task of one file
// newer than sinceID, or (nil, nil) when none exists. The filter runs in the
// database so a file with a long task history is not loaded to answer it.
func (r *Repository) NewestInFlightTask(fileID, sinceID uint) (*model.AITask, error) {
	var task model.AITask
	err := r.db.
		Where("file_id = ? AND task_id > ? AND status IN ?", fileID, sinceID, []string{"queued", "running"}).
		Order("task_id DESC").
		First(&task).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &task, nil
}

// FailRunning marks every running task failed with the given reason (restart
// sweep) and returns the number of affected rows.
func (r *Repository) FailRunning(reason string) (int64, error) {
	res := r.db.Model(&model.AITask{}).
		Where("status = ?", "running").
		Updates(map[string]any{"status": "failed", "error": reason})
	return res.RowsAffected, res.Error
}

// CountTasksByStatus counts task rows in one state.
func (r *Repository) CountTasksByStatus(status string) (int64, error) {
	var n int64
	err := r.db.Model(&model.AITask{}).Where("status = ?", status).Count(&n).Error
	return n, err
}

// LatestTaskPerFile returns the newest task row of every file in one query,
// where newest means the largest task id.
func (r *Repository) LatestTaskPerFile() ([]model.AITask, error) {
	var tasks []model.AITask
	err := r.db.Where("task_id IN (?)",
		r.db.Model(&model.AITask{}).Select("MAX(task_id)").Group("file_id"),
	).Find(&tasks).Error
	return tasks, err
}

// LatestTaskByFiles returns the newest task row of each requested file, keyed
// by file id. Files without a task are absent from the map.
func (r *Repository) LatestTaskByFiles(fileIDs []uint) (map[uint]*model.AITask, error) {
	latest := make(map[uint]*model.AITask, len(fileIDs))
	if len(fileIDs) == 0 {
		return latest, nil
	}
	var tasks []model.AITask
	err := r.db.
		Where("task_id IN (?)", r.db.Model(&model.AITask{}).
			Select("MAX(task_id)").
			Where("file_id IN ?", fileIDs).
			Group("file_id")).
		Find(&tasks).Error
	if err != nil {
		return nil, err
	}
	for i := range tasks {
		latest[tasks[i].FileID] = &tasks[i]
	}
	return latest, nil
}
