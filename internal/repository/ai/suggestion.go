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
	repo   *Repository
	status string
	fileID uint
	taskID uint
	offset int
	limit  int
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

// Exec returns one page of suggestions ordered by suggestion_id plus the
// filtered total. Limit(0) means unlimited.
func (op *SuggestionListOperation) Exec() ([]model.AISuggestion, int64, error) {
	cq := op.repo.db.Model(&model.AISuggestion{})
	if op.status != "" {
		cq = cq.Where("review_status = ?", op.status)
	}
	if op.fileID > 0 {
		cq = cq.Where("file_id = ?", op.fileID)
	}
	if op.taskID > 0 {
		cq = cq.Where("task_id = ?", op.taskID)
	}
	var total int64
	cq.Count(&total)

	q := op.repo.db.Model(&model.AISuggestion{})
	if op.status != "" {
		q = q.Where("review_status = ?", op.status)
	}
	if op.fileID > 0 {
		q = q.Where("file_id = ?", op.fileID)
	}
	if op.taskID > 0 {
		q = q.Where("task_id = ?", op.taskID)
	}
	q = q.Order("suggestion_id")
	if op.limit > 0 {
		q = q.Offset(op.offset).Limit(op.limit)
	}
	var suggestions []model.AISuggestion
	err := q.Find(&suggestions).Error
	return suggestions, total, err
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
