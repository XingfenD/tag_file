package ai

import (
	"errors"
	"time"

	"github.com/XingfenD/tag_file/internal/model"
	"gorm.io/gorm"
)

// batchSize keeps one statement under SQLite's bound-variable limit.
const batchSize = 100

// CreateSuggestions backfills each SuggestionID in the passed items.
func (r *Repository) CreateSuggestions(items []model.AISuggestion) error {
	return r.db.CreateInBatches(&items, batchSize).Error
}

func (r *Repository) CountSuggestionsByStatus(status string) (int64, error) {
	var n int64
	err := r.db.Model(&model.AISuggestion{}).Where("review_status = ?", status).Count(&n).Error
	return n, err
}

// FindSuggestion loads a suggestion by primary key; returns (nil, nil) when absent.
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

// applySuggestionFilters narrows q by status, file and match ("reuse"/"new");
// count and row queries share it so a filter applies to both.
func applySuggestionFilters(q *gorm.DB, status string, fileID uint, match string) *gorm.DB {
	if status != "" {
		q = q.Where("ai_suggestions.review_status = ?", status)
	}
	if fileID > 0 {
		q = q.Where("ai_suggestions.file_id = ?", fileID)
	}
	switch match {
	case "reuse":
		q = q.Where("ai_suggestions.matched_tag_id IS NOT NULL")
	case "new":
		q = q.Where("ai_suggestions.matched_tag_id IS NULL")
	}
	return q
}

// SuggestionFileSummary is one file's matching suggestion count on the grouped
// review page.
type SuggestionFileSummary struct {
	FileID uint  `gorm:"column:file_id"`
	Count  int64 `gorm:"column:cnt"`
}

// ListSuggestionFileSummaries returns each matching file's suggestion count in
// file order (by earliest suggestion id); files with no matches are absent.
func (r *Repository) ListSuggestionFileSummaries(status string, fileID uint, match string) ([]SuggestionFileSummary, error) {
	var rows []SuggestionFileSummary
	err := applySuggestionFilters(r.db.Model(&model.AISuggestion{}), status, fileID, match).
		Select("ai_suggestions.file_id, COUNT(*) AS cnt").
		Group("ai_suggestions.file_id").
		Order("MIN(ai_suggestions.suggestion_id)").
		Scan(&rows).Error
	return rows, err
}

// ListSuggestionsByFileIDs returns every matching suggestion of the given
// files ordered by suggestion id; callers re-group them in file order.
func (r *Repository) ListSuggestionsByFileIDs(status, match string, fileIDs []uint) ([]model.AISuggestion, error) {
	if len(fileIDs) == 0 {
		return nil, nil
	}
	var suggestions []model.AISuggestion
	err := applySuggestionFilters(r.db.Model(&model.AISuggestion{}), status, 0, match).
		Where("ai_suggestions.file_id IN ?", fileIDs).
		Order("ai_suggestions.suggestion_id").
		Find(&suggestions).Error
	return suggestions, err
}

type SuggestionUpdateOperation struct {
	repo        *Repository
	suggestion  *model.AISuggestion
	cols        []string
	onlyPending bool
}

func (r *Repository) UpdateSuggestion(s *model.AISuggestion) *SuggestionUpdateOperation {
	return &SuggestionUpdateOperation{repo: r, suggestion: s}
}

// The pinned tag id is always written, so a rename clears it instead of leaving
// the row pointing at the tag it used to match.
func (op *SuggestionUpdateOperation) SetFinal(category, tag, value string, tagID *uint) *SuggestionUpdateOperation {
	op.cols = append(op.cols, "final_category_name", "final_tag_name", "final_value", "final_tag_id")
	op.suggestion.FinalCategoryName = category
	op.suggestion.FinalTagName = tag
	op.suggestion.FinalValue = value
	op.suggestion.FinalTagID = tagID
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

// IfPending restricts the write to a row still awaiting review. Two reviewers
// (or a review racing an approve) can pass the service's in-memory check at the
// same time; the conditional write is what decides who actually lands.
func (op *SuggestionUpdateOperation) IfPending() *SuggestionUpdateOperation {
	op.onlyPending = true
	return op
}

// Exec writes only the columns whose setters were called and reports how many
// rows changed. A conditional update (IfPending) answers 0 when the row was
// closed by someone else first.
func (op *SuggestionUpdateOperation) Exec() (int64, error) {
	if len(op.cols) == 0 {
		res := op.repo.db.Save(op.suggestion)
		return res.RowsAffected, res.Error
	}
	q := op.repo.db.Model(op.suggestion).Select(op.cols)
	if op.onlyPending {
		q = q.Where("review_status = ?", "pending")
	}
	res := q.Updates(*op.suggestion)
	return res.RowsAffected, res.Error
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
	return r.countPending(nil)
}

// CountPendingByFiles aggregates pending suggestions for the given file IDs.
// An empty slice returns an empty map without querying the database.
func (r *Repository) CountPendingByFiles(fileIDs []uint) (map[uint]int64, error) {
	if len(fileIDs) == 0 {
		return map[uint]int64{}, nil
	}
	return r.countPending(fileIDs)
}

func (r *Repository) countPending(fileIDs []uint) (map[uint]int64, error) {
	var rows []pendingCountRow
	q := r.db.Model(&model.AISuggestion{}).
		Select("file_id, COUNT(*) as cnt").
		Where("review_status = ?", "pending")
	if len(fileIDs) > 0 {
		q = q.Where("file_id IN ?", fileIDs)
	}
	if err := q.Group("file_id").Scan(&rows).Error; err != nil {
		return nil, err
	}

	counts := make(map[uint]int64, len(rows))
	for _, row := range rows {
		counts[row.FileID] = row.Cnt
	}
	return counts, nil
}
