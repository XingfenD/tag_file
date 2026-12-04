package ai

import (
	"fmt"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/serr"
)

// DeleteTask removes one task and its still-pending suggestions; reviewed
// proposals stay as history. A queued row is deletable (that is a cancel), and
// so is a running row no live recognition owns — the same stalled-row escape
// hatch RetryTask offers. The repository delete is conditional on the status
// read here, so a worker claim landing in between refuses the delete instead of
// pulling the row out from under the run.
func (s *Service) DeleteTask(taskID uint) error {
	err := s.withTask(taskID, func(task *model.AITask) error {
		if task.Status == TaskRunning && s.liveTask() == task.TaskID {
			return serr.Conflictf("识别任务 %d 正在执行中, 请等待它结束", task.TaskID)
		}
		affected, err := s.aiRepo.DeleteTask(task.TaskID, task.Status)
		if err != nil {
			return fmt.Errorf("删除识别任务失败: %w", err)
		}
		if affected == 0 {
			return serr.Conflictf("任务状态已变化, 请刷新后重试")
		}
		return nil
	})
	if err != nil {
		return err
	}
	// A delete can remove the row an idle worker was about to claim; poke the
	// queue so the next queued task is picked up without another enqueue.
	s.w.wakeBus.Publish()
	s.notifyChange()
	return nil
}
