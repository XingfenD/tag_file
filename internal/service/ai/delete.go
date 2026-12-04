package ai

import (
	"fmt"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/serr"
)

// DeleteTask 删任务及其未审建议（已审的留作历史）；queued 可删即取消，无在飞识别的
// zombie running 同样可删（与 RetryTask 同门）。repo 删除以先前读到的状态为条件：worker
// 中途认领则拒绝删除，而不是从运行中的任务脚下抽走行。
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
