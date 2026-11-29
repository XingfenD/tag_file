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

// FileStatuses derives the display label of every requested file from the two
// AI tables. The rule looks at the file's newest task, i.e. the one with the
// largest task id (the autoincrement key orders a file's whole history):
//
//	no task at all               -> absent from the map (the UI reads 未识别)
//	queued or running            -> AIStatusRunning
//	failed                       -> AIStatusFailed
//	done, pending proposals      -> AIStatusPending
//	done, nothing left to review -> AIStatusApproved
//
// Both tables are read once and the reduction happens in memory, so the cost
// does not depend on how many ids are asked for.
func (s *Service) FileStatuses(fileIDs []uint) (map[uint]string, error) {
	statuses := make(map[uint]string, len(fileIDs))
	if len(fileIDs) == 0 {
		// Never nil, so a JSON caller marshals {} instead of null.
		return statuses, nil
	}

	latest, err := s.latestTasks()
	if err != nil {
		return nil, err
	}
	pending, err := s.aiRepo.CountPendingByFile()
	if err != nil {
		return nil, fmt.Errorf("统计待审建议失败: %w", err)
	}

	for _, fileID := range fileIDs {
		task := latest[fileID]
		if task == nil {
			continue
		}
		// Only task.Status decides; an unexpected value leaves the file out of
		// the map rather than guessing. Not `task.Error != ""`: a done task can
		// carry text there when the model answer exceeded maxTaskSuggestions and
		// the discarded remainder was recorded alongside kept proposals.
		switch task.Status {
		case TaskQueued, TaskRunning:
			statuses[fileID] = AIStatusRunning
		case TaskFailed:
			statuses[fileID] = AIStatusFailed
		case TaskDone:
			// The pending count is per file while the rule above is about the
			// newest task; an older run's leftover proposals cannot be
			// attributed here because every path that queues a replacement
			// clears the file's pending proposals first (see enqueue.go).
			if pending[fileID] > 0 {
				statuses[fileID] = AIStatusPending
			} else {
				statuses[fileID] = AIStatusApproved
			}
		}
	}
	return statuses, nil
}

// FileStatus is the one-file form of FileStatuses, for a detail panel. A file
// with no recognition history has no status: the empty string and no error.
func (s *Service) FileStatus(fileID uint) (string, error) {
	statuses, err := s.FileStatuses([]uint{fileID})
	if err != nil {
		return "", err
	}
	return statuses[fileID], nil
}
