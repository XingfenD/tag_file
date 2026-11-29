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

// maxTaskSuggestions caps how many proposals one task persists. The
// guarantee this pipeline states — a task never leaves half a suggestion set
// behind — rests on the write being one statement: CreateSuggestions starts a
// fresh INSERT every 100 rows with no transaction between them
// (internal/repository/ai/suggestion_create.go), and a failure in a second
// batch would leave a partial pending set under a "failed" task; staying
// below that boundary keeps every set this task can write an atomic INSERT.
// The cap is applied to the parsed answer rather than the built rows, so a
// discarded row never pays for the library lookups buildSuggestions runs.
//
// The remainder is stated, not silently dropped: the first maxTaskSuggestions
// rows are kept, the rest discarded, and the task's Error records what was
// thrown away while the status still becomes "done" — reviewers see a
// complete (truncated) set plus a note about the loss, never a split write.
// The cap acts on the cross-frame merged set (after mergeRawTags), never on
// any single frame's answer.
const maxTaskSuggestions = 50

// processTask turns one claimed task into pending suggestions, or into a
// failed task carrying the reason. It owns the status column: every step of
// the pipeline reports through it, so exactly one place stops a task from
// being "running".
//
// Suggestions are written once, at the end, capped below the repository's
// un-transactional 100-row batch boundary so the proposal write is a single
// statement. The review queue therefore never holds half a set: the worst
// case is a whole set plus a task that still reads "failed" because the
// status write after the insert went wrong. An answer larger than the cap is
// truncated, and the truncation is reported in Error rather than dropped — a
// human reading a half answer is worse off than one reading an error.
func (s *Service) processTask(task *model.AITask) (err error) {
	// The one place this task stops being "running". The recover sits inside
	// the defer so a panic reaches the same terminal write an ordinary error
	// does: a row left "running" claims work nobody is doing, and an
	// unrecovered panic would take the whole WebUI down. Reason for the
	// reviewer, stack for the operator.
	defer func() {
		if p := recover(); p != nil {
			log.Printf("[ai] 任务 %d 识别过程 panic: %v\n%s", task.TaskID, p, debug.Stack())
			err = fmt.Errorf("识别过程发生 panic: %v", p)
		}
		if err == nil {
			return
		}
		if updateErr := s.aiRepo.UpdateTask(task).SetStatus(TaskFailed).SetError(err.Error()).Exec(); updateErr != nil {
			// The row stays "running", which RetryTask accepts for a running row
			// no live worker owns — that is the user's way out of this state.
			log.Printf("[ai] 任务 %d 置为失败时写库出错: %v", task.TaskID, updateErr)
		}
	}()
	return s.recognize(task)
}

// recognize dispatches the two entries of the split pipeline: a normal task
// runs stage one (vision, every successful frame's raw answer stored verbatim)
// and hands the stored texts to stage two; a task carrying SourceTaskID is the
// 只重新整理 entry and skips vision entirely (recognizeRefineTask, refine.go).
func (s *Service) recognize(task *model.AITask) error {
	if task.SourceTaskID != 0 {
		return s.recognizeRefineTask(task)
	}
	return s.recognizeVisionTask(task)
}

// recognizeVisionTask is the pinned step order of stage one, in one piece:
// file → settings → client → frames → prompt(按整理开关分流) → 逐帧 model 一次
// → 成功即落原文. Parsing, merging, capping and the terminal write belong to
// stage two (refine.go), which reads the raw answers back from the table —
// 「阶段二输入统一从库读」. Only the frameLoss ledger of frames whose answer
// never reached the table stays in memory across the handoff, so the off-mode
// notes can still name exactly the lost frames.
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

	// The seams below carry their own deadlines (120s of ffmpeg, 180s of HTTP), and
	// stopping mid-flight would risk the all-or-nothing property above.
	ctx := context.Background()

	frames, err := s.loadFrames(ctx, file, settings)
	if err != nil {
		return err
	}
	// 提示词分流: 整理开启时识图只管描述(格式与库对齐随整理提示词走), 关闭时
	// 仍用 BuildPrompt 原文 —— 与单段管线一字不差是 off 兼容的一部分。
	prompt := visionFreePrompt
	if !refineEnabled(settings) {
		if prompt, err = s.BuildPrompt(); err != nil {
			return err
		}
	}

	// 逐帧识别: 每帧一次 Recognize(单图切片)。传输失败(或原文写库失败)的帧没有
	// 原文行, 只记进 lost 这套内存簿记, 注记文案由阶段二重建; 成功的帧无论答案是
	// 不是合法 JSON 都先逐字落库 —— 这正是落库的价值(畸形答案日后可靠重整理救回)。
	// 一帧坏掉只丢那一帧(部分成功沿用「done + Error 说明」的先例, 截断即其原型);
	// 全帧皆败无事可写, 整任务失败, 首条原因以 %w 包裹保住归因链。
	lost := make(frameLoss)
	stored := false
	for i, frame := range frames {
		output, err := client.Recognize(ctx, prompt, [][]byte{frame})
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
	// File.FilePath 是相对工作区根存的路径; 工作区由 file 服务注入, 与进程当前
	// 目录无关, 所以 --source 指向别处时也能找到媒体。
	root := s.fileSvc.WorkspaceRoot()
	if root == "" {
		return nil, fmt.Errorf("工作区未配置, 无法定位 %s", file.FilePath)
	}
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
		// 真实的抽帧实现在返回 0 帧时自己就先报错了, 到这里只会是过滤把帧全丢了。
		// 拿空图集去问模型只会换回一条没头没尾的失败, 不如在这里说清楚。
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

	var invented []string
	items := make([]model.AISuggestion, 0, len(raws))
	for _, raw := range raws {
		var matchedID *uint
		if known[raw.Category] {
			// matchTag 只对存在的分类调用。它对陌生分类的答案本来就是「未命中」, 但
			// 每问一次会 log 一行, 一批新词能把 stderr 刷满 —— 所以在这里分流, 陌生
			// 分类统一汇总成下面的一行(集中降噪)。
			matchedID, err = s.matchTag(raw.Category, raw.Tag)
			if err != nil {
				return nil, fmt.Errorf("匹配建议 %s/%s 失败: %w", raw.Category, raw.Tag, err)
			}
		} else {
			invented = append(invented, raw.Category)
		}

		items = append(items, model.AISuggestion{
			TaskID: task.TaskID,
			FileID: task.FileID,
			// 原始输出与生效值同值入库: 审核只改 Final*, 模型说过什么永远留着。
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

// categoryList names the distinct invented categories of one task, ordered so the
// summary line is reproducible. 空分类也要有个名字, 否则它在日志里是隐形的。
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

// frameIndexList names the failed frames of one task in the partial-failure note:
// the indexes are 1-based (they are what a reviewer counts when they count frames)
// and joined by 「、」, the same separator categoryList uses for readable lists.
func frameIndexList(indexes []int) string {
	parts := make([]string, 0, len(indexes))
	for _, index := range indexes {
		parts = append(parts, strconv.Itoa(index))
	}
	return strings.Join(parts, "、")
}
