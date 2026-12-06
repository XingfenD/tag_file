package ai

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"

	"github.com/XingfenD/tag_file/internal/model"
)

// maxTaskSuggestions caps stored proposals per task below the repository's
// 100-row batch size so each task's insert stays atomic. Overflow rows are
// truncated on the merged set and recorded on task.Error.
const maxTaskSuggestions = 50

// processTask turns a claimed task into pending suggestions or a failed task
// with a cause. It alone owns the status columns, and suggestions plus the
// terminal state commit in one transaction, never leaving the queue half-set.
func (s *Service) processTask(task *model.AITask) (err error) {
	// The recover sits inside the defer so a panic reaches the same terminal
	// write an ordinary error does: a row left "running" claims work nobody
	// owns, and an unrecovered panic takes the whole process down.
	defer func() {
		if p := recover(); p != nil {
			log.Printf("[ai] 任务 %d 识别过程 panic: %v\n%s", task.TaskID, p, debug.Stack())
			err = fmt.Errorf("识别过程发生 panic: %v", p)
		}
		if err == nil {
			return
		}
		if updateErr := s.failTask(task, err); updateErr != nil {
			// The row stays "running", which RetryTask accepts for a running row
			// no live worker owns — that is the user's way out of this state.
			log.Printf("[ai] 任务 %d 置为失败时写库出错: %v", task.TaskID, updateErr)
		}
	}()
	return s.recognize(task)
}

// failTask writes a task's terminal failure. A frame count already known when
// frames were loaded rides along: a run that failed in stage two must not look
// like it never saw a frame, or a later refine rerun would inherit 0.
func (s *Service) failTask(task *model.AITask, cause error) error {
	update := s.aiRepo.UpdateTask(task).SetStatus(TaskFailed).SetError(cause.Error())
	if task.FrameCount > 0 {
		update = update.SetFrameCount(task.FrameCount)
	}
	return update.Exec()
}

// recognize dispatches the pipeline entries: a normal task runs stage one
// (vision; every successful frame's raw answer stored verbatim) and hands the
// stored texts to stage two; a SourceTaskID task is the refine-only entry.
func (s *Service) recognize(task *model.AITask) error {
	if task.SourceTaskID != 0 {
		return s.recognizeRefineTask(task)
	}
	return s.recognizeVisionTask(task)
}

// recognizeVisionTask is stage one: resolve file, settings, client and
// frames, then store every successful frame's raw answer verbatim. Only
// frameLoss stays in memory — lost frames have no rows for stage two to see.
func (s *Service) recognizeVisionTask(task *model.AITask) error {
	file, err := s.fileSvc.FindByID(task.FileID)
	if err != nil {
		return fmt.Errorf("查询文件 %d 失败: %w", task.FileID, err)
	}
	if file == nil {
		// Enqueued and then deleted or unindexed; the row outlived the file.
		return fmt.Errorf("文件 %d 已不在库里, 无法识别", task.FileID)
	}

	settings := s.Settings()
	if err := checkProviderModel(settings); err != nil {
		return err
	}
	client := s.Client
	if client == nil {
		// Built per task (NewService deliberately leaves Client nil), so editing the
		// provider, address or model takes effect on the next file without a restart.
		client = newVisionClient(settings)
	}

	// The seams below carry their own deadlines (120s of ffmpeg, 180s of
	// HTTP); nothing is written until the tail transaction, so abandoning
	// mid-run would risk the all-or-nothing outcome for no saved work.
	ctx := context.Background()

	frames, err := s.loadFrames(ctx, file, settings)
	if err != nil {
		return err
	}
	// Recorded before recognition so a mid-run failure still persists how many
	// frames existed; see failTask.
	task.FrameCount = len(frames)
	// With refine on, vision only describes and the refine prompt carries
	// the library contract; with refine off, the vision prompt itself must
	// already ask for the parseable suggestion format, so BuildPrompt is used.
	prompt := visionFreePrompt
	if !RefineEnabled(settings) {
		if prompt, err = s.BuildPrompt(); err != nil {
			return err
		}
	}

	// Successful answers are stored verbatim, malformed ones too so a later
	// re-refine can read them; failures only enter the lost ledger. All
	// frames failing fails the task, with %w keeping the first cause.
	lost := make(frameLoss)
	stored := false
	for i, frame := range frames {
		output, err := client.Complete(ctx, prompt, [][]byte{frame})
		if err == nil {
			record := model.AIFrameOutput{
				TaskID:     task.TaskID,
				FileID:     task.FileID,
				FrameIndex: i + 1,
				RawText:    output,
			}
			err = s.aiRepo.CreateFrameOutput(&record)
		}
		if err != nil {
			lost.add(i+1, err)
			continue
		}
		stored = true
	}
	if !stored {
		return fmt.Errorf(allFramesFailedFormat, len(frames), lost.firstErr())
	}
	outputs, err := s.aiRepo.ListFrameOutputs(task.TaskID)
	if err != nil {
		return fmt.Errorf("读取任务 %d 的识图原文失败: %w", task.TaskID, err)
	}
	return s.refineStage(task, outputs, settings, lost, len(frames))
}

// loadFrames produces the image half of the model request: the file itself for an
// image, deduplicated frames for a video.
func (s *Service) loadFrames(ctx context.Context, file *model.File, settings Settings) ([][]byte, error) {
	kind, ok := IsMediaFile(file.FilePath)
	if !ok {
		// Enqueue gates on the same predicate, so this only fires for a row whose
		// extension changed under us — worth naming instead of sending to the model.
		return nil, fmt.Errorf("文件 %s 不是可识别的图片或视频", file.FilePath)
	}
	// File.FilePath is relative to the workspace root, which the file
	// service normalises to an absolute path at construction, so lookups
	// never depend on the process's current directory.
	root := s.fileSvc.WorkspaceRoot()
	path := filepath.Join(root, file.FilePath)

	if kind == kindImage {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("读取图片 %s 失败: %w", file.FilePath, err)
		}
		return [][]byte{data}, nil
	}

	extracted, err := s.Extractor.Extract(ctx, path, settings.FrameInterval, settings.MaxFrames)
	if err != nil {
		return nil, fmt.Errorf("视频 %s 抽帧失败: %w", file.FilePath, err)
	}
	// The extractor handed its scratch directory over with the paths; from
	// here it is this function's job to delete it, whatever happens below.
	defer extracted.Cleanup()
	kept, err := FilterSimilarFrames(extracted.Paths, settings.DiffThreshold, settings.MaxFrames)
	if err != nil {
		return nil, fmt.Errorf("视频 %s 过滤近似帧失败: %w", file.FilePath, err)
	}
	if len(kept) == 0 {
		// Real extractors error on 0 frames themselves, so only the filter
		// can empty the set; an empty request would fail later causelessly.
		return nil, fmt.Errorf("视频 %s 过滤后没有可用帧", file.FilePath)
	}
	return kept, nil
}

// buildSuggestions turns the model's raw terms into review-queue rows: every field
// the model wrote is stored verbatim, the effective values start as a copy of it,
// and nothing is created in the tag library — the human decides that at review.
func (s *Service) buildSuggestions(task *model.AITask, raws []RawTag) ([]model.AISuggestion, error) {
	known, err := s.knownCategories()
	if err != nil {
		return nil, err
	}
	library, err := s.loadTagLibrary()
	if err != nil {
		return nil, err
	}

	var invented []string
	items := make([]model.AISuggestion, 0, len(raws))
	for _, raw := range raws {
		var matchedID *uint
		if known[raw.Category] {
			// Unknown categories are summarised in one log line below instead of
			// producing a miss entry per suggestion.
			matchedID = matchTag(library, raw.Category, raw.Tag)
		} else {
			invented = append(invented, raw.Category)
		}

		items = append(items, model.AISuggestion{
			TaskID: task.TaskID,
			FileID: task.FileID,
			// Original and effective values enter identical: review edits
			// only Final*, so what the model said stays forever.
			CategoryName:      raw.Category,
			TagName:           raw.Tag,
			TagValue:          raw.Value,
			FinalCategoryName: raw.Category,
			FinalTagName:      raw.Tag,
			FinalValue:        raw.Value,
			MatchedTagID:      matchedID,
			ReviewStatus:      ReviewPending,
		})
	}
	if len(invented) > 0 {
		log.Printf("[ai] 任务 %d: 模型提出了 %d 条未知分类的建议(%s), 原样进待审队列",
			task.TaskID, len(invented), categoryList(invented))
	}
	return items, nil
}

// knownCategories is the category set the prompt showed the model, read once per
// task: anything outside it is a name the model made up rather than a lookup miss.
func (s *Service) knownCategories() (map[string]bool, error) {
	categories, _, err := s.categorySvc.ListCategories(0, 0)
	if err != nil {
		return nil, fmt.Errorf("读取分类列表失败: %w", err)
	}
	known := make(map[string]bool, len(categories))
	for _, category := range categories {
		known[category.CategoryName] = true
	}
	return known, nil
}

// categoryList names the distinct invented categories of one task, ordered so
// the summary line is reproducible; an empty name still gets a label so it
// cannot go invisible in the log.
func categoryList(names []string) string {
	seen := make(map[string]bool, len(names))
	list := make([]string, 0, len(names))
	for _, name := range names {
		if seen[name] {
			continue
		}
		seen[name] = true
		if name == "" {
			name = "(空)"
		}
		list = append(list, name)
	}
	sort.Strings(list)
	return strings.Join(list, "、")
}

// frameIndexList names the failed frames of one task in the partial-failure
// note: the indexes are 1-based (they are what a reviewer counts when they
// count frames) and joined into a readable list.
func frameIndexList(indexes []int) string {
	parts := make([]string, 0, len(indexes))
	for _, index := range indexes {
		parts = append(parts, strconv.Itoa(index))
	}
	return strings.Join(parts, "、")
}

// frameIndexSpan names a contiguous 1-based frame range; the dash means "all
// of these", which two endpoint indexes alone would not convey.
func frameIndexSpan(first, last int) string {
	if first == last {
		return strconv.Itoa(first)
	}
	return strconv.Itoa(first) + "-" + strconv.Itoa(last)
}
