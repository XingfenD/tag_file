package ai

import (
	"fmt"

	"github.com/XingfenD/tag_file/internal/model"
)

// This file holds the read-only pass-throughs the WebUI API layer needs so
// that cmd/webui/ never reaches into internal/repository/ai. Each method is
// pure delegation, building the repository chain its handler used to build;
// once one grows a filter, a default or a re-order it has stopped being a
// pass-through and belongs next to its writer.

// ListTasks returns one page of recognition tasks ordered by task id plus the
// filtered total; status "" lists every task, limit 0 means unlimited.
func (s *Service) ListTasks(status string, offset, limit int) ([]model.AITask, int64, error) {
	return s.aiRepo.ListTasks().ByStatus(status).Offset(offset).Limit(limit).Exec()
}

// ListSuggestions returns one page of tag proposals ordered by suggestion id
// plus the filtered total; status "" lists every review state and fileID 0
// adds no file filter.
func (s *Service) ListSuggestions(status string, fileID uint, offset, limit int) ([]model.AISuggestion, int64, error) {
	return s.aiRepo.ListSuggestions().ByStatus(status).ByFileID(fileID).Offset(offset).Limit(limit).Exec()
}

// PendingCountByFile returns the count of still-pending suggestions per file
// (a file with none is absent from the map). FileStatuses reads the same
// counts internally and deliberately does not go through here: one derives a
// display label, the other reports a number, so a request that wants both
// pays two reads rather than sharing one snapshot.
// PendingSuggestionCount is the size of the review queue.
func (s *Service) PendingSuggestionCount() (int64, error) {
	n, err := s.aiRepo.CountSuggestionsByStatus(ReviewPending)
	if err != nil {
		return 0, fmt.Errorf("统计待审建议失败: %w", err)
	}
	return n, nil
}

// RunningTaskCount is how many recognitions are live right now.
func (s *Service) RunningTaskCount() (int64, error) {
	n, err := s.aiRepo.CountTasksByStatus(TaskRunning)
	if err != nil {
		return 0, fmt.Errorf("统计运行中任务失败: %w", err)
	}
	return n, nil
}

func (s *Service) PendingCountByFile() (map[uint]int64, error) {
	return s.aiRepo.CountPendingByFile()
}

// FindTask loads one task by primary key and answers (nil, nil) when absent.
func (s *Service) FindTask(taskID uint) (*model.AITask, error) {
	return s.aiRepo.FindTask(taskID)
}

// ListFrameOutputs returns every stored first-pass answer of one task ordered
// by frame index (a task without stored frames yields a non-nil empty slice).
func (s *Service) ListFrameOutputs(taskID uint) ([]model.AIFrameOutput, error) {
	return s.aiRepo.ListFrameOutputs(taskID)
}

// RawCountsBySource returns the count of stored frame outputs per first-pass
// task in one aggregation (a task without stored frames is absent from the
// map). The task list fills a whole page's has_raw through it; callers resolve
// a refine task to its source id first, so the map is keyed by vision-task id.
func (s *Service) RawCountsBySource(sourceIDs []uint) (map[uint]int64, error) {
	return s.aiRepo.RawCountsBySource(sourceIDs)
}
