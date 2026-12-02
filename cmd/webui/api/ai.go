package api

import (
	"fmt"
	"strconv"
	"time"

	"github.com/XingfenD/tag_file/internal/model"
	aiSvc "github.com/XingfenD/tag_file/internal/service/ai"
	"github.com/gin-gonic/gin"
)

// Page sizes of the two AI list endpoints; the two-stage pattern is the one
// HandleListConfig uses (parsePagination with total 0 → query →
// computePagination with the real total).
const (
	aiTaskPageSize            = 5
	aiSuggestionPageSize      = 20
	aiSuggestionGroupPageSize = 10
)

// AITaskItem is the JSON representation of one recognition task.
//
// Error is the task row's Error column verbatim and is NOT a failure flag: an
// over-cap run keeps its stored suggestions, stays "done" and records the
// discarded remainder here — only Status decides success or failure.
// PendingCount is the file's still-unreviewed suggestion count; every path
// that re-queues a file clears stale pending rows first, so in practice these
// belong to the run this row is from.
//
// CreatedAt and UpdatedAt are RFC3339 in UTC — both always carry the "Z"
// suffix, so a consumer may sort or diff the strings without knowing the
// server's zone.
//
// SourceTaskID is 0 on a first-pass task and points at the original vision
// task on a refine run (always the first hop, never an in-between refine).
// RefineStatus is the row's stage-two marker verbatim ("" on a single-stage
// task). HasRaw reports stored first-pass answers — for a refine run that is
// its source's, since a refine row never stores raws of its own. CanRefine
// adds the server-side refine-endpoint gate — the 「重新整理」 button's
// condition — while raw viewing stays on HasRaw alone.
type AITaskItem struct {
	TaskID       uint   `json:"task_id"`
	FileID       uint   `json:"file_id"`
	FilePath     string `json:"file_path"`
	FileName     string `json:"file_name"`
	Status       string `json:"status"`
	Error        string `json:"error"`
	FrameCount   int    `json:"frame_count"`
	PendingCount int64  `json:"pending_count"`
	SourceTaskID uint   `json:"source_task_id"`
	RefineStatus string `json:"refine_status"`
	HasRaw       bool   `json:"has_raw"`
	CanRefine    bool   `json:"can_refine"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
}

// AISuggestionItem is the JSON representation of one tag proposal. CategoryName
// / TagName / TagValue are what the model said and are never rewritten; the
// Final* values are the reviewer-editable effective ones, starting as a copy —
// an untouched row has both halves equal. MatchedTagPath is the tag-tree path
// behind MatchedTagID, empty when nothing matched.
type AISuggestionItem struct {
	SuggestionID      uint   `json:"suggestion_id"`
	FileID            uint   `json:"file_id"`
	FilePath          string `json:"file_path"`
	CategoryName      string `json:"category_name"`
	TagName           string `json:"tag_name"`
	TagValue          string `json:"tag_value"`
	FinalCategoryName string `json:"final_category_name"`
	FinalTagName      string `json:"final_tag_name"`
	FinalValue        string `json:"final_value"`
	MatchedTagID      *uint  `json:"matched_tag_id"`
	MatchedTagPath    string `json:"matched_tag_path"`
	ReviewStatus      string `json:"review_status"`
}

// AISuggestionGroup is one file's proposals on the grouped review page. Every
// suggestion in the group belongs to FileID; FilePath is empty when the file
// row no longer exists. Pages never split a file, so the group is complete.
type AISuggestionGroup struct {
	FileID      uint               `json:"file_id"`
	FilePath    string             `json:"file_path"`
	Suggestions []AISuggestionItem `json:"suggestions"`
}

// ---------------------------------------------------------------------------
// Tasks
// ---------------------------------------------------------------------------

// HandleEnqueueAITasks responds to POST /api/ai/tasks.
// Takes an explicit list of repeatable `paths`, or one `dir` (+ `recursive`),
// plus `force`. Both forms are relative to the scan root, exactly like
// File.FilePath and like `dir` on POST /api/files/scan; `.` means the root.
// `paths` wins when both are sent: `dir` and `recursive` are then ignored, not
// merged in, so a form that carries both must expect only its checked files.
// A file that the gate refuses is reported in `skipped` — a list of
// {path, reason} objects, serialized straight from ai.SkippedFile — so a
// partially accepted batch is a success, not an error.
func (rt *Router) HandleEnqueueAITasks(c *gin.Context) {
	paths := c.PostFormArray("paths")
	dir := c.PostForm("dir")
	force := c.PostForm("force") == "true"

	var (
		result *aiSvc.EnqueueResult
		err    error
	)
	switch {
	case len(paths) > 0:
		result, err = rt.AISvc.EnqueuePaths(paths, force)
	case dir != "":
		recursive := c.PostForm("recursive") == "true"
		result, err = rt.AISvc.EnqueueDir(dir, recursive, force)
	default:
		respondErr(c, "参数不完整: 需要 paths 或 dir")
		return
	}
	if err != nil {
		respondServiceErr(c, err)
		return
	}

	respondOK(c, fmt.Sprintf("已加入队列 %d 个文件, 跳过 %d 个", len(result.Queued), len(result.Skipped)), map[string]any{
		"queued":  len(result.Queued),
		"skipped": result.Skipped,
	})
}

// HandleListAITasks responds to GET /api/ai/tasks.
// Supports ?status=X&page=N; an empty status lists every task. Ordered by
// task id, i.e. submission order.
func (rt *Router) HandleListAITasks(c *gin.Context) {
	pg := parsePagination(c, 0, aiTaskPageSize)
	offset := (pg.Page - 1) * pg.PageSize

	tasks, total, err := rt.AISvc.ListTasks(c.Query("status"), offset, pg.PageSize)
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	pg = computePagination(total, pg.Page, pg.PageSize)

	pending, err := rt.AISvc.PendingCountByFile()
	if err != nil {
		respondServiceErr(c, err)
		return
	}

	fileIDs := make([]uint, 0, len(tasks))
	for i := range tasks {
		fileIDs = append(fileIDs, tasks[i].FileID)
	}
	files, err := rt.filesOf(fileIDs)
	if err != nil {
		respondServiceErr(c, err)
		return
	}

	// has_raw follows the task that actually stores the answers (a refine run
	// reads its source's), resolved for the whole page in one aggregated read
	// over deduped source ids — never one query per row.
	sourceIDs := make([]uint, 0, len(tasks))
	seen := make(map[uint]bool, len(tasks))
	for i := range tasks {
		id := rawSourceID(&tasks[i])
		if !seen[id] {
			seen[id] = true
			sourceIDs = append(sourceIDs, id)
		}
	}
	rawCounts, err := rt.AISvc.RawCountsBySource(sourceIDs)
	if err != nil {
		respondServiceErr(c, err)
		return
	}

	// can_refine is has_raw AND the server-side refine-endpoint check, read
	// once for the whole page; has_raw itself stays pure existence because
	// viewing stored answers is never gated on the endpoint being on.
	canRefine := aiSvc.RefineEnabled(rt.AISvc.Settings())

	items := make([]AITaskItem, 0, len(tasks))
	for i := range tasks {
		task := &tasks[i]
		file := files[task.FileID]
		hasRaw := rawCounts[rawSourceID(task)] > 0
		items = append(items, AITaskItem{
			TaskID:       task.TaskID,
			FileID:       task.FileID,
			FilePath:     filePathOf(file),
			FileName:     fileNameOf(file),
			Status:       task.Status,
			Error:        task.Error,
			FrameCount:   task.FrameCount,
			PendingCount: pending[task.FileID],
			SourceTaskID: task.SourceTaskID,
			RefineStatus: task.RefineStatus,
			HasRaw:       hasRaw,
			CanRefine:    hasRaw && canRefine,
			// .UTC() is load-bearing: created_at arrives zone-naive UTC (the
			// column's CURRENT_TIMESTAMP default; GORM omits it from the INSERT)
			// while GORM writes updated_at as a local offset-bearing time, so raw
			// rendering would spell one instant "…Z" and the next "…+08:00" and
			// break any string sort or duration diff. UTC() respells the instant
			// without moving it.
			CreatedAt: task.CreatedAt.UTC().Format(time.RFC3339),
			UpdatedAt: task.UpdatedAt.UTC().Format(time.RFC3339),
		})
	}

	respondOK(c, "ok", map[string]any{
		"items":      items,
		"pagination": pg,
	})
}

// HandleRetryAITask responds to POST /api/ai/tasks/retry.
// A failed task is retryable, and so is a running one this process's worker is not
// executing; the reason (unknown id, a status that is neither, a live run, the file
// already having a newer run in flight) comes back as the error message.
func (rt *Router) HandleRetryAITask(c *gin.Context) {
	taskID, ok := parseUintForm(c, "task_id", "无效的任务ID")
	if !ok {
		return
	}
	if err := rt.AISvc.RetryTask(taskID); err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "任务已重新加入队列")
}

// HandleRefineAITask responds to POST /api/ai/tasks/refine.
// Queues a 只重新整理 run over the raw answers the task's vision source already
// stored — no frames, no GPU. Every refusal (unknown id, a status that is
// neither done nor failed, no stored raws, the refine endpoint off, a live or
// newer in-flight run) comes back as the service's error message verbatim.
func (rt *Router) HandleRefineAITask(c *gin.Context) {
	taskID, ok := parseUintForm(c, "task_id", "无效的任务ID")
	if !ok {
		return
	}
	if err := rt.AISvc.RefineTask(taskID); err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "任务已加入重新整理队列")
}

// AITaskRawItem is one stored first-pass answer, the row shape of the raw
// endpoint's payload. FrameIndex is the position in the video's frame sequence
// the items are ordered by.
type AITaskRawItem struct {
	FrameIndex int    `json:"frame_index"`
	RawText    string `json:"raw_text"`
}

// HandleAITaskRaw responds to GET /api/ai/tasks/:id/raw.
// Returns the first pass verbatim in frame order; a refine run stores no raws
// of its own and is served through the same rawSourceID resolution has_raw and
// RefineTask use, so the list never advertises a raw this endpoint lacks. An
// unknown id is the service-side wording, not an empty list.
func (rt *Router) HandleAITaskRaw(c *gin.Context) {
	id, ok := parseUintParam(c, "id", "无效的任务ID")
	if !ok {
		return
	}
	task, err := rt.AISvc.FindTask(id)
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	if task == nil {
		respondNotFound(c, fmt.Sprintf("识别任务 %d 不存在", id))
		return
	}
	outputs, err := rt.AISvc.ListFrameOutputs(rawSourceID(task))
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	items := make([]AITaskRawItem, 0, len(outputs))
	for i := range outputs {
		items = append(items, AITaskRawItem{
			FrameIndex: outputs[i].FrameIndex,
			RawText:    outputs[i].RawText,
		})
	}
	respondOK(c, "ok", map[string]any{"items": items})
}

// HandleDeleteAITask responds to DELETE /api/ai/tasks/:id.
// Removes the task and its still-pending suggestions; reviewed proposals stay.
// A live running task is refused by the service, a stalled one is deletable.
func (rt *Router) HandleDeleteAITask(c *gin.Context) {
	id, ok := parseUintParam(c, "id", "无效的任务ID")
	if !ok {
		return
	}
	if err := rt.AISvc.DeleteTask(id); err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "任务已删除")
}

// ---------------------------------------------------------------------------
// Suggestions
// ---------------------------------------------------------------------------

// HandleListAISuggestions responds to GET /api/ai/suggestions.
// Supports ?status=X&page=N&file_id=M&match=all|reuse|new; the status defaults
// to pending, which is the review queue. file_id, when present, must be a real
// id. With group_by=file the page unit is a file and the response carries
// `groups`; every other request keeps the flat `items` shape.
func (rt *Router) HandleListAISuggestions(c *gin.Context) {
	status := c.Query("status")
	if status == "" {
		status = aiSvc.ReviewPending
	}

	fileID, ok := optionalUintQuery(c, "file_id")
	if !ok {
		respondErr(c, "无效的文件ID")
		return
	}

	match := c.Query("match")
	switch match {
	case "", "all", "reuse", "new":
	default:
		respondErr(c, "无效的匹配过滤参数")
		return
	}

	if c.Query("group_by") == "file" {
		pg := parsePagination(c, 0, aiSuggestionGroupPageSize)

		files, err := rt.AISvc.ListSuggestionFileSummaries(status, fileID, match)
		if err != nil {
			respondServiceErr(c, err)
			return
		}
		var total int64
		for _, f := range files {
			total += f.Count
		}
		pages := packSuggestionFiles(files, pg.PageSize)
		pg = suggestionPagination(pg.Page, pg.PageSize, total, pages)

		var pageFiles []aiSvc.SuggestionFileSummary
		if pg.TotalPages > 0 {
			pageFiles = pages[pg.Page-1]
		}
		fileIDs := make([]uint, 0, len(pageFiles))
		for _, f := range pageFiles {
			fileIDs = append(fileIDs, f.FileID)
		}

		suggestions, err := rt.AISvc.ListSuggestionsByFileIDs(status, match, fileIDs)
		if err != nil {
			respondServiceErr(c, err)
			return
		}
		items, err := rt.suggestionItems(suggestions)
		if err != nil {
			respondServiceErr(c, err)
			return
		}

		byFile := make(map[uint][]AISuggestionItem, len(fileIDs))
		for _, item := range items {
			byFile[item.FileID] = append(byFile[item.FileID], item)
		}
		groups := make([]AISuggestionGroup, 0, len(pageFiles))
		for _, f := range pageFiles {
			group := AISuggestionGroup{FileID: f.FileID, Suggestions: byFile[f.FileID]}
			if len(group.Suggestions) == 0 {
				group.Suggestions = []AISuggestionItem{}
			} else {
				group.FilePath = group.Suggestions[0].FilePath
			}
			groups = append(groups, group)
		}

		respondOK(c, "ok", map[string]any{
			"groups":     groups,
			"pagination": pg,
		})
		return
	}

	pg := parsePagination(c, 0, aiSuggestionPageSize)
	offset := (pg.Page - 1) * pg.PageSize

	suggestions, total, err := rt.AISvc.ListSuggestions(status, fileID, match, offset, pg.PageSize)
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	pg = computePagination(total, pg.Page, pg.PageSize)

	items, err := rt.suggestionItems(suggestions)
	if err != nil {
		respondServiceErr(c, err)
		return
	}

	respondOK(c, "ok", map[string]any{
		"items":      items,
		"pagination": pg,
	})
}

// suggestionItems resolves each proposal's file path and matched tag path for
// the JSON representation; the flat and grouped responses share it.
func (rt *Router) suggestionItems(suggestions []model.AISuggestion) ([]AISuggestionItem, error) {
	fileIDs := make([]uint, 0, len(suggestions))
	tagIDs := make([]uint, 0, len(suggestions))
	for i := range suggestions {
		fileIDs = append(fileIDs, suggestions[i].FileID)
		if suggestions[i].MatchedTagID != nil {
			tagIDs = append(tagIDs, *suggestions[i].MatchedTagID)
		}
	}
	files, err := rt.filesOf(fileIDs)
	if err != nil {
		return nil, err
	}
	paths := rt.TagSvc.TagPathsByIDs(tagIDs)

	items := make([]AISuggestionItem, 0, len(suggestions))
	for i := range suggestions {
		s := &suggestions[i]
		path := ""
		if s.MatchedTagID != nil {
			path = paths[*s.MatchedTagID]
		}
		items = append(items, AISuggestionItem{
			SuggestionID:      s.SuggestionID,
			FileID:            s.FileID,
			FilePath:          filePathOf(files[s.FileID]),
			CategoryName:      s.CategoryName,
			TagName:           s.TagName,
			TagValue:          s.TagValue,
			FinalCategoryName: s.FinalCategoryName,
			FinalTagName:      s.FinalTagName,
			FinalValue:        s.FinalValue,
			MatchedTagID:      s.MatchedTagID,
			MatchedTagPath:    path,
			ReviewStatus:      s.ReviewStatus,
		})
	}
	return items, nil
}

// packSuggestionFiles groups complete files into pages without exceeding the
// suggestion budget. A file larger than the budget gets its own page so it is
// never split or skipped.
func packSuggestionFiles(files []aiSvc.SuggestionFileSummary, budget int) [][]aiSvc.SuggestionFileSummary {
	var pages [][]aiSvc.SuggestionFileSummary
	var current []aiSvc.SuggestionFileSummary
	var count int64
	for _, f := range files {
		if len(current) > 0 && count+f.Count > int64(budget) {
			pages = append(pages, current)
			current = nil
			count = 0
		}
		current = append(current, f)
		count += f.Count
	}
	if len(current) > 0 {
		pages = append(pages, current)
	}
	return pages
}

// suggestionPagination builds the pager envelope for packed file pages. Page
// count comes from the packing, not from total/budget, because pages may end
// early to keep a file whole.
func suggestionPagination(page, pageSize int, total int64, pages [][]aiSvc.SuggestionFileSummary) Pagination {
	if page < 1 {
		page = 1
	}
	totalPages := len(pages)
	if totalPages == 0 {
		page = 1
	} else if page > totalPages {
		page = totalPages
	}
	pg := Pagination{
		Page:       page,
		PageSize:   pageSize,
		Total:      total,
		TotalPages: totalPages,
		HasPrev:    page > 1,
		HasNext:    page < totalPages,
		PrevPage:   page - 1,
		NextPage:   page + 1,
	}
	if totalPages > 0 {
		start := 0
		for i := 0; i < page-1; i++ {
			for _, f := range pages[i] {
				start += int(f.Count)
			}
		}
		pg.Start = start + 1
		pg.End = start
		for _, f := range pages[page-1] {
			pg.End += int(f.Count)
		}
	}
	return pg
}

// HandleUpdateAISuggestion responds to PUT /api/ai/suggestions/:id.
// Rewrites the three effective values of a pending proposal. Only a pending row
// is editable; an approved or rejected one is refused by the service.
func (rt *Router) HandleUpdateAISuggestion(c *gin.Context) {
	id, ok := parseUintParam(c, "id", "无效的建议ID")
	if !ok {
		return
	}
	if err := rt.AISvc.UpdateSuggestion(id,
		c.PostForm("category_name"), c.PostForm("tag_name"), c.PostForm("tag_value")); err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "建议已更新")
}

// HandleApproveAISuggestions responds to POST /api/ai/suggestions/approve.
// Files the selected proposals: missing terms are created, the value is
// associated with the file. One bad id does not drag the batch down, it comes
// back in `failures` as a list of {id, msg} objects (ai.Failure as it is).
func (rt *Router) HandleApproveAISuggestions(c *gin.Context) {
	ids, ok := parseIDSlice(c, "ids")
	if !ok {
		return
	}
	approved, failures, err := rt.AISvc.Approve(ids)
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, fmt.Sprintf("已通过 %d 条建议", approved), map[string]any{
		"approved": approved,
		"failures": nonNilFailures(failures),
	})
}

// HandleRejectAISuggestions responds to POST /api/ai/suggestions/reject.
// Closes the selected proposals without touching the tag library; `failures`
// has the same {id, msg} shape as the approve response.
func (rt *Router) HandleRejectAISuggestions(c *gin.Context) {
	ids, ok := parseIDSlice(c, "ids")
	if !ok {
		return
	}
	rejected, failures, err := rt.AISvc.Reject(ids)
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, fmt.Sprintf("已拒绝 %d 条建议", rejected), map[string]any{
		"rejected": rejected,
		"failures": nonNilFailures(failures),
	})
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// parseIDSlice reads a repeatable id field. A value that never was an id has
// no `failures` entry to report, so the whole request is refused with the
// standard 400 shape; the second return reports that a response was written.
func parseIDSlice(c *gin.Context, key string) ([]uint, bool) {
	raw := c.PostFormArray(key)
	if len(raw) == 0 {
		respondErr(c, "参数不完整: 未选择任何建议")
		return nil, false
	}
	ids := make([]uint, 0, len(raw))
	for _, item := range raw {
		id, err := strconv.ParseUint(item, 10, 64)
		if err != nil || id == 0 {
			respondErr(c, "无效的建议ID: "+item)
			return nil, false
		}
		ids = append(ids, uint(id))
	}
	return ids, true
}

// nonNilFailures keeps an all-good batch on `"failures":[]` instead of `null`,
// so the review page need not branch on two spellings of "nothing went wrong".
func nonNilFailures(failures []aiSvc.Failure) []aiSvc.Failure {
	if failures == nil {
		return []aiSvc.Failure{}
	}
	return failures
}

// rawSourceID resolves which task row stores the frame outputs behind this
// one: a refine run reads its first-pass source — already normalized to the
// original vision task, so one hop is the whole chain — and every other task
// its own row. has_raw and the raw endpoint share this and cannot disagree.
func rawSourceID(task *model.AITask) uint {
	if task.SourceTaskID != 0 {
		return task.SourceTaskID
	}
	return task.TaskID
}

// filesOf loads the file rows behind a page of ids in one deduplicated query,
// because the AI tables only carry file ids. A file that has since left the
// index renders as a blank path while its task and proposal rows stay visible,
// so review history is not lost.
func (rt *Router) filesOf(fileIDs []uint) (map[uint]*model.File, error) {
	seen := make(map[uint]bool, len(fileIDs))
	ids := make([]uint, 0, len(fileIDs))
	for _, id := range fileIDs {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	files := make(map[uint]*model.File, len(ids))
	if len(ids) == 0 {
		return files, nil
	}
	rows, err := rt.FileSvc.FindByIDs(ids)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		files[rows[i].FileID] = &rows[i]
	}
	return files, nil
}

func filePathOf(file *model.File) string {
	if file == nil {
		return ""
	}
	return file.FilePath
}

func fileNameOf(file *model.File) string {
	if file == nil {
		return ""
	}
	return file.FileName
}
