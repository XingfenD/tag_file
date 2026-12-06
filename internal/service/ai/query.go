package ai

import (
	"fmt"

	"github.com/XingfenD/tag_file/internal/model"
	repoAI "github.com/XingfenD/tag_file/internal/repository/ai"
	"github.com/XingfenD/tag_file/internal/service/serr"
)

// SuggestionFileSummary 是分组审核页一个文件的命中建议数。
type SuggestionFileSummary = repoAI.SuggestionFileSummary

// 只读透传，让 HTTP 层不直接 import internal/repository/ai；
// 返回形状与过滤语义以 repository/ai 的文档为准。

func (s *Service) ListTasks(status string, offset, limit int) ([]model.AITask, int64, error) {
	return s.aiRepo.ListTasks().ByStatus(status).Offset(offset).Limit(limit).Exec()
}

func (s *Service) ListSuggestionFileSummaries(status string, fileID uint, match string) ([]SuggestionFileSummary, error) {
	return s.aiRepo.ListSuggestionFileSummaries(status, fileID, match)
}

func (s *Service) ListSuggestionsByFileIDs(status, match string, fileIDs []uint) ([]model.AISuggestion, error) {
	return s.aiRepo.ListSuggestionsByFileIDs(status, match, fileIDs)
}

func (s *Service) PendingSuggestionCount() (int64, error) {
	n, err := s.aiRepo.CountSuggestionsByStatus(ReviewPending)
	if err != nil {
		return 0, fmt.Errorf("统计待审建议失败: %w", err)
	}
	return n, nil
}

func (s *Service) RunningTaskCount() (int64, error) {
	n, err := s.aiRepo.CountTasksByStatus(TaskRunning)
	if err != nil {
		return 0, fmt.Errorf("统计运行中任务失败: %w", err)
	}
	return n, nil
}

func (s *Service) PendingCountByFiles(fileIDs []uint) (map[uint]int64, error) {
	return s.aiRepo.CountPendingByFiles(fileIDs)
}

// FindTask answers serr.NotFound when the task row is gone.
func (s *Service) FindTask(taskID uint) (*model.AITask, error) {
	task, err := s.aiRepo.FindTask(taskID)
	if err != nil {
		return nil, err
	}
	if task == nil {
		return nil, serr.NotFoundf("识别任务 %d 不存在", taskID)
	}
	return task, nil
}

func (s *Service) ListFrameOutputs(taskID uint) ([]model.AIFrameOutput, error) {
	return s.aiRepo.ListFrameOutputs(taskID)
}

// RawCountsBySource 供任务列表整页填 has_raw；调用方先把整理任务解析成源 id，
// map 因此以识图任务 id 为键。
func (s *Service) RawCountsBySource(sourceIDs []uint) (map[uint]int64, error) {
	return s.aiRepo.RawCountsBySource(sourceIDs)
}
