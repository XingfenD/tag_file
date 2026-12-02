package ai

import (
	"errors"
	"time"

	"github.com/XingfenD/tag_file/internal/model"
	"gorm.io/gorm"
)

const batchSize = 100

// CreateSuggestions batch-inserts suggestions and backfills each SuggestionID
// (same shape as internal/repository/file/create_batch.go).
func (r *Repository) CreateSuggestions(items []model.AISuggestion) error {
	for i := 0; i < len(items); i += batchSize {
		end := i + batchSize
		if end > len(items) {
			end = len(items)
		}
		if err := r.db.Create(items[i:end]).Error; err != nil {
			return err
		}
	}
	return nil
}

// FindSuggestion loads a suggestion by primary key; returns (nil, nil) when absent.
// CountSuggestionsByStatus counts review rows in one state.
func (r *Repository) CountSuggestionsByStatus(status string) (int64, error) {
	var n int64
	err := r.db.Model(&model.AISuggestion{}).Where("review_status = ?", status).Count(&n).Error
	return n, err
}

func (r *Repository) FindSuggestion(id uint) (*model.AISuggestion, error) {
	var suggestion model.AISuggestion
	err := r.db.First(&suggestion, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &suggestion, nil
}

type SuggestionListOperation struct {
	repo    *Repository
	status  string
	fileID  uint
	fileIDs []uint
	taskID  uint
	match   string
	offset  int
	limit   int
}

func (r *Repository) ListSuggestions() *SuggestionListOperation {
	return &SuggestionListOperation{repo: r}
}

func (op *SuggestionListOperation) ByStatus(status string) *SuggestionListOperation {
	op.status = status
	return op
}

func (op *SuggestionListOperation) ByFileID(fileID uint) *SuggestionListOperation {
	op.fileID = fileID
	return op
}

func (op *SuggestionListOperation) ByFileIDs(ids []uint) *SuggestionListOperation {
	op.fileIDs = ids
	return op
}

// ByMatch narrows to proposals that reuse an existing tag ("reuse") or that
// propose a new term ("new"); "" and "all" leave the set untouched.
func (op *SuggestionListOperation) ByMatch(match string) *SuggestionListOperation {
	op.match = match
	return op
}

func (op *SuggestionListOperation) ByTaskID(taskID uint) *SuggestionListOperation {
	op.taskID = taskID
	return op
}

func (op *SuggestionListOperation) Offset(n int) *SuggestionListOperation {
	op.offset = n
	return op
}

func (op *SuggestionListOperation) Limit(n int) *SuggestionListOperation {
	op.limit = n
	return op
}

// apply narrows q with the operation's filters; count and row queries share it
// so a filter can never apply to only one of them.
func (op *SuggestionListOperation) apply(q *gorm.DB) *gorm.DB {
	if op.status != "" {
		q = q.Where("review_status = ?", op.status)
	}
	if op.fileID > 0 {
		q = q.Where("file_id = ?", op.fileID)
	}
	if len(op.fileIDs) > 0 {
		q = q.Where("file_id IN ?", op.fileIDs)
	}
	if op.taskID > 0 {
		q = q.Where("task_id = ?", op.taskID)
	}
	switch op.match {
	case "reuse":
		q = q.Where("matched_tag_id IS NOT NULL")
	case "new":
		q = q.Where("matched_tag_id IS NULL")
	}
	return q
}

// Exec returns one page of suggestions ordered by suggestion_id plus the
// filtered total. Limit(0) means unlimited.
func (op *SuggestionListOperation) Exec() ([]model.AISuggestion, int64, error) {
	var total int64
	if err := op.apply(op.repo.db.Model(&model.AISuggestion{})).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	q := op.apply(op.repo.db.Model(&model.AISuggestion{})).Order("suggestion_id")
	if op.limit > 0 {
		q = q.Offset(op.offset).Limit(op.limit)
	}
	var suggestions []model.AISuggestion
	err := q.Find(&suggestions).Error
	return suggestions, total, err
}

type suggestionFileRow struct {
	FileID uint `gorm:"column:file_id"`
}

// ListSuggestionFileIDs returns one page of distinct files holding suggestions
// that pass the filters, ordered by each file's earliest suggestion id, plus
// the total number of such files.
func (r *Repository) ListSuggestionFileIDs(status string, fileID uint, match string, offset, limit int) ([]uint, int64, error) {
	op := &SuggestionListOperation{repo: r, status: status, fileID: fileID, match: match}

	var total int64
	if err := op.apply(r.db.Model(&model.AISuggestion{})).
		Select("COUNT(DISTINCT file_id)").Scan(&total).Error; err != nil {
		return nil, 0, err
	}

	q := op.apply(r.db.Model(&model.AISuggestion{})).
		Select("file_id, MIN(suggestion_id) AS first_id").
		Group("file_id").
		Order("MIN(suggestion_id)")
	if limit > 0 {
		q = q.Offset(offset).Limit(limit)
	}
	var rows []suggestionFileRow
	if err := q.Scan(&rows).Error; err != nil {
		return nil, 0, err
	}
	ids := make([]uint, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.FileID)
	}
	return ids, total, nil
}

type SuggestionUpdateOperation struct {
	repo       *Repository
	suggestion *model.AISuggestion
	cols       []string
}

func (r *Repository) UpdateSuggestion(s *model.AISuggestion) *SuggestionUpdateOperation {
	return &SuggestionUpdateOperation{repo: r, suggestion: s}
}

// SetFinal rewrites only the reviewed final category/tag/value; the original
// model output fields stay untouched for comparison during review.
func (op *SuggestionUpdateOperation) SetFinal(category, tag, value string) *SuggestionUpdateOperation {
	op.cols = append(op.cols, "final_category_name", "final_tag_name", "final_value")
	op.suggestion.FinalCategoryName = category
	op.suggestion.FinalTagName = tag
	op.suggestion.FinalValue = value
	return op
}

// SetReview writes the review status, the approved tag id (may be nil) and
// reviewed_at.
func (op *SuggestionUpdateOperation) SetReview(status string, approvedTagID *uint) *SuggestionUpdateOperation {
	op.cols = append(op.cols, "review_status", "approved_tag_id", "reviewed_at")
	op.suggestion.ReviewStatus = status
	op.suggestion.ApprovedTagID = approvedTagID
	now := time.Now()
	op.suggestion.ReviewedAt = &now
	return op
}

// Exec writes only the columns whose setters were called (cols whitelist,
// same shape as internal/repository/tag/update.go).
func (op *SuggestionUpdateOperation) Exec() error {
	if len(op.cols) == 0 {
		return op.repo.db.Save(op.suggestion).Error
	}
	return op.repo.db.Model(op.suggestion).Select(op.cols).Updates(*op.suggestion).Error
}

// DeletePendingByFile removes the not yet reviewed suggestions of one file
// (called before re-enqueuing so pending proposals do not pile up) and returns
// the number of deleted rows.
func (r *Repository) DeletePendingByFile(fileID uint) (int64, error) {
	res := r.db.Where("file_id = ? AND review_status = ?", fileID, "pending").
		Delete(&model.AISuggestion{})
	return res.RowsAffected, res.Error
}

type pendingCountRow struct {
	FileID uint
	Cnt    int64
}

// CountPendingByFile aggregates pending suggestions per file in one query.
// Files without pending suggestions are absent from the result.
func (r *Repository) CountPendingByFile() (map[uint]int64, error) {
	var rows []pendingCountRow
	err := r.db.Model(&model.AISuggestion{}).
		Select("file_id, COUNT(*) as cnt").
		Where("review_status = ?", "pending").
		Group("file_id").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	counts := make(map[uint]int64, len(rows))
	for _, row := range rows {
		counts[row.FileID] = row.Cnt
	}
	return counts, nil
}
