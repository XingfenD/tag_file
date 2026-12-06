package ai

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"

	"github.com/XingfenD/tag_file/internal/model"
	"gorm.io/gorm"
)

// refineBatchSize is how many stored frames go into one refine call: 20 raw
// answers plus the library prompt stay inside the text model's context, and
// one call per batch keeps cross-frame normalisation (synonyms, dedupe) working.
const refineBatchSize = 20

// Refine statuses stored in ai_tasks.refine_status. Empty string — no
// constant — means stage two never ran; pending is written where stage two
// begins, done/failed are its terminal values.
const (
	RefinePending = "pending"
	RefineDone    = "done"
	RefineFailed  = "failed"
)

// allFramesFailedFormat is the terminal error when no frame's answer survives:
// shared verbatim by stage one (no row stored) and off-mode stage two (rows
// present but every parse failed).
const allFramesFailedFormat = "全部 %d 帧识别失败, 首条原因: %w"

// frameLoss is stage one's ledger of frames whose raw answer never reached the
// frame table; carried to stage two in memory because lost frames have no rows
// to read back. Keys are 1-based; indexes() is sorted, firstErr() the earliest.
type frameLoss map[int]error

// add records one lost frame and never overwrites: a frame already lost at
// stage one cannot also earn a parse failure (its text is not in the table).
func (l frameLoss) add(index int, err error) {
	if _, seen := l[index]; !seen {
		l[index] = err
	}
}

func (l frameLoss) indexes() []int {
	indexes := make([]int, 0, len(l))
	for index := range l {
		indexes = append(indexes, index)
	}
	sort.Ints(indexes)
	return indexes
}

func (l frameLoss) firstErr() error {
	if len(l) == 0 {
		return nil
	}
	return l[l.indexes()[0]]
}

// batchLoss is one refine batch that produced nothing — call or parse —
// carrying the FrameIndex span of the batch (first and last frame it covered),
// the failed/total batch counts for the note ratio, and the reason.
type batchLoss struct {
	first, last   int
	failed, total int
	err           error
}

// recognizeRefineTask is the refine-only entry: stage two runs alone, reading
// back the source task's stored raws without touching files, frames, or vision
// config. A missing source, or the refine endpoint off, fails the task outright.
func (s *Service) recognizeRefineTask(task *model.AITask) error {
	source, err := s.aiRepo.FindTask(task.SourceTaskID)
	if err != nil {
		return fmt.Errorf("查询源任务 %d 失败: %w", task.SourceTaskID, err)
	}
	if source == nil {
		// Deleted after this task was enqueued: its raws went with it.
		return errors.New("源任务没有识图原文")
	}
	outputs, err := s.aiRepo.ListFrameOutputs(source.TaskID)
	if err != nil {
		return fmt.Errorf("读取任务 %d 的识图原文失败: %w", source.TaskID, err)
	}
	if len(outputs) == 0 {
		return errors.New("源任务没有识图原文")
	}

	settings := s.Settings()
	if !RefineEnabled(settings) {
		return errors.New("整理端点未开启")
	}
	// Stage two trusts the rows it reads: frames lost at stage one leave no
	// rows, so this ledger starts empty. FrameCount inherits the source's;
	// when unset, the raw count keeps a done task from storing 0.
	frameCount := source.FrameCount
	if frameCount == 0 {
		frameCount = len(outputs)
	}
	return s.refineStage(task, outputs, settings, make(frameLoss), frameCount)
}

// refineStage is the stage two shared by both entries, fed with raws read
// back from the frame table. Settings are read once per task so both stages
// agree; frameCount is the note denominator and the stored FrameCount.
func (s *Service) refineStage(task *model.AITask, outputs []model.AIFrameOutput, settings Settings, lost frameLoss, frameCount int) error {
	if RefineEnabled(settings) {
		return s.refineBatched(task, outputs, settings, lost, frameCount)
	}
	return s.refineDirect(task, outputs, lost, frameCount)
}

// refineDirect is the off-mode stage two: per-frame ParseSuggestions over the
// stored texts, then the shared merge/cap/write tail. The note ledger is the
// union, in frame order, of stage one's losses and this pass's parse failures.
func (s *Service) refineDirect(task *model.AITask, outputs []model.AIFrameOutput, lost frameLoss, frameCount int) error {
	merged := make([]RawTag, 0, len(outputs))
	for _, output := range outputs {
		raws, err := ParseSuggestions(output.RawText)
		if err != nil {
			lost.add(output.FrameIndex, err)
			continue
		}
		merged = append(merged, raws...)
	}
	if len(merged) == 0 {
		// Also covers rows stored but every parse failed: every frame is in
		// lost by now, and firstErr is the earliest in frame order.
		return fmt.Errorf(allFramesFailedFormat, frameCount, lost.firstErr())
	}
	return s.finalizeSuggestions(task, merged, lost, nil, frameCount, false)
}

// refineBatched is the on-mode stage two: batches of refineBatchSize raws,
// one text-only call each. A bad batch loses only its labels and names its
// frame span in the note; the model name is checked before any call.
func (s *Service) refineBatched(task *model.AITask, outputs []model.AIFrameOutput, settings Settings, lost frameLoss, frameCount int) error {
	if err := checkRefineModel(settings); err != nil {
		return err
	}
	// The library is the same for every batch, so render it once instead of
	// re-reading the tag table inside each refine call.
	library, err := s.renderPromptLibrary()
	if err != nil {
		return fmt.Errorf("构建整理提示词: %w", err)
	}

	// pending sits at stage two's real start (after validation and prompt
	// build): a call failing before this point must not leave pending behind.
	s.markRefinePending(task)

	client := s.RefineClient
	if client == nil {
		// Built per task: editing the refine endpoint takes effect on the
		// next run without a restart.
		client = newRefineClient(settings)
	}
	// The seam carries its own deadline; abandoning mid-flight would put the
	// whole suggestion set at risk.
	ctx := context.Background()

	merged := make([]RawTag, 0, len(outputs))
	totalBatches := (len(outputs) + refineBatchSize - 1) / refineBatchSize
	var lostBatches []batchLoss
	for start := 0; start < len(outputs); start += refineBatchSize {
		end := min(start+refineBatchSize, len(outputs))
		batch := outputs[start:end]
		out, err := s.refineBatch(ctx, client, library, batch)
		if err == nil {
			var raws []RawTag
			raws, err = ParseSuggestions(out)
			if err == nil {
				merged = append(merged, raws...)
				continue
			}
		}
		lostBatches = append(lostBatches, batchLoss{
			first: batch[0].FrameIndex,
			last:  batch[len(batch)-1].FrameIndex,
			total: totalBatches,
			err:   err,
		})
	}
	if len(lostBatches) == totalBatches {
		// No batch produced usable output: fail the task, naming the cheap
		// recovery — the raws stay stored, so a re-refine costs no GPU.
		return s.failRefine(task, fmt.Errorf("全部 %d 批整理失败, 可重新整理, 首条原因: %w", totalBatches, lostBatches[0].err))
	}
	for i := range lostBatches {
		lostBatches[i].failed = len(lostBatches)
	}
	return s.finalizeSuggestions(task, merged, lost, lostBatches, frameCount, true)
}

// refineBatch builds and sends one batch's text-only refine call.
func (s *Service) refineBatch(ctx context.Context, client VisionClient, library string, batch []model.AIFrameOutput) (string, error) {
	return client.Complete(ctx, formatRefinePrompt(library, batch), nil)
}

// markRefinePending records that stage two has started. The column is a UI
// hint whose terminal value is written later; a failed hint write costs only
// the hint, not the task.
func (s *Service) markRefinePending(task *model.AITask) {
	if err := s.aiRepo.UpdateTask(task).SetRefineStatus(RefinePending).Exec(); err != nil {
		log.Printf("[ai] 任务 %d 整理状态置 pending 时写库出错: %v", task.TaskID, err)
		return
	}
	// Stage two can run long on text work invisible to the UI; push now.
	s.notifyChange()
}

// failRefine writes stage two's own terminal RefineStatus before handing the
// reason up to processTask's deferred write: the two writes touch disjoint
// column whitelists (the defer owns status/error, this owns refine_status).
func (s *Service) failRefine(task *model.AITask, err error) error {
	if updateErr := s.aiRepo.UpdateTask(task).SetRefineStatus(RefineFailed).Exec(); updateErr != nil {
		log.Printf("[ai] 任务 %d 整理状态置 failed 时写库出错: %v", task.TaskID, updateErr)
	}
	return err
}

// finalizeSuggestions is the tail shared by both modes and both entries:
// merge, cap, match, then write the suggestions and the terminal update in
// one transaction. Off mode leaves RefineStatus at its empty value.
func (s *Service) finalizeSuggestions(task *model.AITask, merged []RawTag, lost frameLoss, lostBatches []batchLoss, frameCount int, refined bool) error {
	merged = mergeRawTags(merged)

	var notes []string
	if len(lost) > 0 {
		notes = append(notes, fmt.Sprintf("第 %s 帧识别失败(%d/%d), 首条原因: %v",
			frameIndexList(lost.indexes()), len(lost), frameCount, lost.firstErr()))
	}
	for _, batch := range lostBatches {
		// A batch is a contiguous frame span, so it renders as 21-30 rather
		// than as its two endpoints.
		notes = append(notes, fmt.Sprintf("第 %s 帧整理失败(%d/%d 批), 首条原因: %v",
			frameIndexSpan(batch.first, batch.last), batch.failed, batch.total, batch.err))
	}

	// Cap before the expensive match, on the cross-frame merged count: model
	// answers are unbounded and this runs on the one worker shutdown waits
	// for. Overflow rows are neither matched nor written, only noted above.
	if len(merged) > maxTaskSuggestions {
		total := len(merged)
		notes = append(notes, fmt.Sprintf("模型各帧合并后给出了 %d 条建议, 超过单任务上限 %d 条: 仅写入前 %d 条, 丢弃其余 %d 条",
			total, maxTaskSuggestions, maxTaskSuggestions, total-maxTaskSuggestions))
		merged = merged[:maxTaskSuggestions]
	}

	suggestions, err := s.buildSuggestions(task, merged)
	if err != nil {
		return s.endFailure(task, refined, err)
	}

	// Proposals and the done marker commit together: a done row with no
	// proposals, or proposals under a row that still reads failed, would lie
	// about the run.
	err = s.aiRepo.Transaction(func(tx *gorm.DB) error {
		repo := s.aiRepo.WithTx(tx)
		if err := repo.CreateSuggestions(suggestions); err != nil {
			return fmt.Errorf("写入 %d 条待审建议失败: %w", len(suggestions), err)
		}
		update := repo.UpdateTask(task).SetStatus(TaskDone).SetFrameCount(frameCount)
		if refined {
			// Off mode leaves this column at its only value, ''.
			update = update.SetRefineStatus(RefineDone)
		}
		if len(notes) > 0 {
			update = update.SetError(strings.Join(notes, "；"))
		}
		return update.Exec()
	})
	if err != nil {
		return s.endFailure(task, refined, err)
	}
	return nil
}

// endFailure routes a tail failure through failRefine when refine had started,
// so the hint column never stays "pending" on a task that reached a terminal
// state. Off-mode runs never write pending, so there is nothing to settle.
func (s *Service) endFailure(task *model.AITask, refined bool, err error) error {
	if refined {
		return s.failRefine(task, err)
	}
	return err
}
