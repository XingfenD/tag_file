package ai

import (
	"fmt"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/serr"
	"gorm.io/gorm"
)

// RefineTask queues a 只重新整理 run for one finished task: a stage-two rerun
// over the raw answers its vision source already stored, costing no GPU and no
// frame extraction. It follows RetryTask's enqueue discipline (the old row is
// never rewritten and pending suggestions are cleared first) with its own
// guards: only done and failed rows qualify — a row this process is inside is
// refused, and unlike a retry a stale running row is refused too, because a
// stage-one death mid-frame leaves an unknown raw set that only a retry can
// fix — the source must hold at least one stored raw answer, and the refine
// endpoint must be on. These same facts are re-checked at execution time by
// recognizeRefineTask; these enqueue texts are the ones the UI quotes.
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
		return s.aiRepo.Transaction(func(tx *gorm.DB) error {
			repo := s.aiRepo.WithTx(tx)
			if _, err := repo.DeletePendingByFile(task.FileID); err != nil {
				return fmt.Errorf("清理待审建议失败: %w", err)
			}
			refine := &model.AITask{FileID: task.FileID, Status: TaskQueued, SourceTaskID: sourceID}
			if err := repo.CreateTask(refine); err != nil {
				return fmt.Errorf("创建识别任务失败: %w", err)
			}
			return nil
		})
	})
	if err != nil {
		return err
	}
	s.notifyWake()
	s.notifyChange()
	return nil
}
