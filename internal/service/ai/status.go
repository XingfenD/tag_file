package ai

import "fmt"

// Task statuses stored in ai_tasks.status.
const (
	TaskQueued  = "queued"
	TaskRunning = "running"
	TaskDone    = "done"
	TaskFailed  = "failed"
)

// Review statuses stored in ai_suggestions.review_status. Nothing reaches the
// tag library before a human picks one of the two terminal states.
const (
	ReviewPending  = "pending"
	ReviewApproved = "approved"
	ReviewRejected = "rejected"
)

// File level AI tagging states derived from the two tables above.
// They are display labels only: File.TagDone stays manual and untouched.
const (
	AIStatusRunning  = "running"
	AIStatusFailed   = "failed"
	AIStatusPending  = "pending"
	AIStatusApproved = "approved"
)

// TaskStatuses/AIStatuses/RefineStatuses are the ordered legal-value
// enumerations served to the WebUI; literals are forbidden here so the
// constants above stay the single source.
func TaskStatuses() []string {
	return []string{TaskQueued, TaskRunning, TaskDone, TaskFailed}
}

// AIStatuses lists file-level display states. Rejected suggestions never
// derive a file status, so ReviewRejected has no counterpart here.
func AIStatuses() []string {
	return []string{AIStatusRunning, AIStatusFailed, AIStatusPending, AIStatusApproved}
}

func RefineStatuses() []string {
	return []string{RefinePending, RefineDone, RefineFailed}
}

// FileStatuses 由两张 AI 表推导展示标签，判据是文件最新（max task id）的任务：
// 无任务不进 map（UI 显示未识别）；queued/running → Running；failed → Failed；done
// 且有待审 → Pending，否则 Approved。两表各一次批量读、限定请求 id，归并在内存完成。
func (s *Service) FileStatuses(fileIDs []uint) (map[uint]string, error) {
	statuses := make(map[uint]string, len(fileIDs))
	if len(fileIDs) == 0 {
		// Never nil, so a JSON caller marshals {} instead of null.
		return statuses, nil
	}

	latest, err := s.aiRepo.LatestTaskByFiles(fileIDs)
	if err != nil {
		return nil, err
	}
	pending, err := s.aiRepo.CountPendingByFiles(fileIDs)
	if err != nil {
		return nil, fmt.Errorf("统计待审建议失败: %w", err)
	}

	for _, fileID := range fileIDs {
		task := latest[fileID]
		if task == nil {
			continue
		}
		// Only task.Status decides; an unexpected value leaves the file out of the
		// map. Not `task.Error != ""`: a done task can carry text there when the
		// answer exceeded maxTaskSuggestions and the discarded remainder was recorded.
		switch task.Status {
		case TaskQueued, TaskRunning:
			statuses[fileID] = AIStatusRunning
		case TaskFailed:
			statuses[fileID] = AIStatusFailed
		case TaskDone:
			// Pending is per file while the rule above is about the newest task; an
			// older run's leftovers cannot be attributed here because every path that
			// queues a replacement clears the file's pending proposals first (enqueue.go).
			if pending[fileID] > 0 {
				statuses[fileID] = AIStatusPending
			} else {
				statuses[fileID] = AIStatusApproved
			}
		}
	}
	return statuses, nil
}
