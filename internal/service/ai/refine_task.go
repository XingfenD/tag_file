package ai

import (
	"fmt"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/serr"
)

// RefineTask 为已结束任务入队“只重新整理”：只重算源任务已存原文的阶段二，不耗 GPU
// 也不抽帧，沿用 RetryTask 的入队纪律（旧行不改、先清待审）。自有门槛：仅 done/failed
// 可整理（僵尸 running 也拒绝——半死任务的原文集不完整，只有 retry 能救）、源至少存有一
// 条原文、整理端点必须开启。执行期会再查同样三件事；这里的入队文案是 UI 引用的。
func (s *Service) RefineTask(taskID uint) error {
	err := s.withTask(taskID, func(task *model.AITask) error {
		// The live check precedes the status set, as in RetryTask: a row the
		// worker is inside is not a stale one, and the user gets "wait for it".
		if task.Status == TaskRunning && s.liveTask() == task.TaskID {
			return serr.Conflictf("识别任务 %d 正在执行中, 请等待它结束", task.TaskID)
		}
		if task.Status != TaskDone && task.Status != TaskFailed {
			return serr.Conflictf("仅已完成或失败的任务可重新整理,当前状态 '%s'", task.Status)
		}

		// 归一化: a refine task points at the ORIGINAL vision task, never at the
		// refine row in between, so the raws chain stays one hop deep however
		// often the button is clicked.
		sourceID := RawSourceID(task)
		if task.SourceTaskID != 0 {
			source, err := s.aiRepo.FindTask(sourceID)
			if err != nil {
				return fmt.Errorf("查询源任务 %d 失败: %w", sourceID, err)
			}
			if source == nil {
				return serr.Conflictf("该任务没有识图原文, 无法重新整理")
			}
		}
		rawCounts, err := s.aiRepo.RawCountsBySource([]uint{sourceID})
		if err != nil {
			return fmt.Errorf("读取任务 %d 的识图原文失败: %w", sourceID, err)
		}
		if rawCounts[sourceID] == 0 {
			// The source row is gone or never stored an answer: 阶段二从库读,
			// 库里没有就没有可整理的内容。
			return serr.Conflictf("该任务没有识图原文, 无法重新整理")
		}
		if !RefineEnabled(s.Settings()) {
			return serr.Conflictf("未开启整理端点, 请先在配置页配置")
		}

		// The old row is never rewritten, so without this guard a second click
		// would queue the same file again while the first re-refine waits for the
		// worker — word for word RetryTask's refusal.
		inFlight, err := s.inFlightTask(task.FileID, task.TaskID)
		if err != nil {
			return err
		}
		if inFlight != nil {
			return serr.Conflictf("该文件已有进行中的识别任务 %d,请勿重复提交", inFlight.TaskID)
		}
		// 「最新任务拥有待审集合」: the fresh run would otherwise pile a second
		// copy of the proposals on unreviewed ones. This stays behind every
		// refusal above — a rejected click deletes nothing.
		_, err = s.queueTaskClearingPending(task.FileID, sourceID)
		return err
	})
	if err != nil {
		return err
	}
	s.w.wakeBus.Publish()
	s.notifyChange()
	return nil
}
