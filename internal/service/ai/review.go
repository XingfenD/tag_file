package ai

import (
	"fmt"
	"log"
	"strings"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/serr"
	"github.com/XingfenD/tag_file/internal/service/validate"
	"gorm.io/gorm"
)

// Per-row failure in approve/reject envelopes; the batch error only covers whole-request failure.
type Failure struct {
	ID   uint   `json:"id"`
	Code string `json:"code"`
	Msg  string `json:"msg"`
}

const (
	FailMissing  = "missing"
	FailReviewed = "reviewed"
	FailFailed   = "failed"
)

const (
	msgMissingSuggestion = "建议不存在"
	msgAlreadyReviewed   = "建议已审核"
)

// Only Final* fields change; raw columns stay and reviewed rows are frozen.
func (s *Service) UpdateSuggestion(id uint, categoryName, tagName, tagValue string, finalTagID *uint) error {
	suggestion, err := s.aiRepo.FindSuggestion(id)
	if err != nil {
		return fmt.Errorf("读取建议 %d 失败: %w", id, err)
	}
	if suggestion == nil {
		return serr.NotFoundf("建议 %d 不存在", id)
	}
	if suggestion.ReviewStatus != ReviewPending {
		return serr.Conflictf("建议 %d 已审核(当前 %s), 不能再修改生效值", id, suggestion.ReviewStatus)
	}
	categoryName, err = validate.Name(categoryName, "生效分类", false)
	if err != nil {
		return err
	}
	tagName, err = validate.Name(tagName, "生效标签名", false)
	if err != nil {
		return err
	}
	tagValue, err = validate.Value(tagValue, "生效标签值", false)
	if err != nil {
		return err
	}
	// IfPending closes the race with another reviewer; the pre-check above is only the friendly path.
	affected, err := s.aiRepo.UpdateSuggestion(suggestion).SetFinal(categoryName, tagName, tagValue, finalTagID).IfPending().Exec()
	if err != nil {
		return fmt.Errorf("更新建议 %d 失败: %w", id, err)
	}
	if affected == 0 {
		return serr.Conflictf("建议 %d 已审核, 不能再修改生效值", id)
	}
	s.notifyChange()
	return nil
}

func failureOf(id uint, err error) Failure {
	if _, msg, ok := serr.Classify(err); ok {
		return Failure{ID: id, Code: FailFailed, Msg: msg}
	}
	log.Printf("[ai] suggestion %d: %v", id, err)
	return Failure{ID: id, Code: FailFailed, Msg: serr.InternalMessage}
}

func (s *Service) Approve(ids []uint) (int, []Failure, error) {
	var (
		approved int
		failures []Failure
	)
	for _, id := range ids {
		suggestion, failure, err := s.pendingSuggestion(id)
		if err != nil {
			return approved, failures, err
		}
		if failure != nil {
			failures = append(failures, *failure)
			continue
		}
		if err := s.approveSuggestion(suggestion); err != nil {
			failures = append(failures, failureOf(id, err))
			continue
		}
		approved++
	}
	if approved > 0 {
		s.notifyChange()
	}
	return approved, failures, nil
}

func (s *Service) Reject(ids []uint) (int, []Failure, error) {
	var (
		rejected int
		failures []Failure
	)
	for _, id := range ids {
		suggestion, failure, err := s.pendingSuggestion(id)
		if err != nil {
			return rejected, failures, err
		}
		if failure != nil {
			failures = append(failures, *failure)
			continue
		}
		// approved_tag_id stays NULL: a rejection records "no", not which tag.
		affected, err := s.aiRepo.UpdateSuggestion(suggestion).SetReview(ReviewRejected, nil).IfPending().Exec()
		if err != nil {
			failures = append(failures, failureOf(id, err))
			continue
		}
		if affected == 0 {
			failures = append(failures, Failure{ID: id, Code: FailReviewed, Msg: msgAlreadyReviewed})
			continue
		}
		rejected++
	}
	if rejected > 0 {
		s.notifyChange()
	}
	return rejected, failures, nil
}

func (s *Service) WithTx(tx *gorm.DB) *Service {
	clone := *s
	clone.aiRepo = s.aiRepo.WithTx(tx)
	clone.fileSvc = s.fileSvc.WithTx(tx)
	clone.tagSvc = s.tagSvc.WithTx(tx)
	return &clone
}

func (s *Service) approveSuggestion(suggestion *model.AISuggestion) error {
	return s.aiRepo.Transaction(func(tx *gorm.DB) error {
		return s.WithTx(tx).fileSuggestion(suggestion)
	})
}

func (s *Service) fileSuggestion(suggestion *model.AISuggestion) error {
	// Re-read inside the transaction: a concurrent edit may change Final* between gate and filing.
	fresh, err := s.aiRepo.FindSuggestion(suggestion.SuggestionID)
	if err != nil {
		return fmt.Errorf("读取建议 %d 失败: %w", suggestion.SuggestionID, err)
	}
	if fresh == nil {
		return serr.Conflictf("%s, 请刷新后重试", msgMissingSuggestion)
	}
	if fresh.ReviewStatus != ReviewPending {
		return serr.Conflictf("%s, 请刷新后重试", msgAlreadyReviewed)
	}
	suggestion = fresh

	file, err := s.fileSvc.FindByID(suggestion.FileID)
	if err != nil {
		return err
	}

	tag, err := s.resolveReviewTag(suggestion)
	if err != nil {
		return err
	}

	// Unique index makes repeats idempotent without touching File.TagCnt.
	if _, err := s.fileSvc.EnsureTagInDefaultGroup(file.FileID, tag.TagID, suggestion.FinalValue); err != nil {
		return err
	}

	affected, err := s.aiRepo.UpdateSuggestion(suggestion).SetReview(ReviewApproved, &tag.TagID).IfPending().Exec()
	if err != nil {
		return fmt.Errorf("写入审核结果失败: %w", err)
	}
	if affected == 0 {
		// Closed by another reviewer between gate and write: roll this row back.
		return serr.Conflictf("%s, 请刷新后重试", msgAlreadyReviewed)
	}
	return nil
}

// A pinned tag must still exist in the suggestion's final category.
func (s *Service) resolveReviewTag(suggestion *model.AISuggestion) (*model.Tag, error) {
	if suggestion.FinalTagID == nil || *suggestion.FinalTagID == 0 {
		return s.resolveOrCreateTag(suggestion.FinalCategoryName, suggestion.FinalTagName)
	}
	if strings.TrimSpace(suggestion.FinalCategoryName) == "" {
		return nil, serr.Invalidf("建议 %s 的生效分类为空, 请先在审核时补上分类", suggestion.FinalTagName)
	}
	category, err := s.categorySvc.FindByName(suggestion.FinalCategoryName)
	if err != nil {
		return nil, err
	}
	if category == nil {
		return nil, serr.NotFoundf("分类项 '%s' 不存在，请先创建分类项", suggestion.FinalCategoryName)
	}
	tag, err := s.tagSvc.FindByID(*suggestion.FinalTagID)
	if err != nil {
		return nil, err
	}
	if tag.CategoryID != category.CategoryID {
		return nil, serr.Invalidf("指定的标签 ID %d 不属于分类 '%s'", *suggestion.FinalTagID, suggestion.FinalCategoryName)
	}
	return tag, nil
}

// Reuses a same-name tag in the category or creates a root; ambiguity is an error and TagValue is untouched.
func (s *Service) resolveOrCreateTag(categoryName, tagName string) (*model.Tag, error) {
	if strings.TrimSpace(categoryName) == "" {
		return nil, serr.Invalidf("建议 %s 的生效分类为空, 请先在审核时补上分类", tagName)
	}
	if strings.TrimSpace(tagName) == "" {
		return nil, serr.Invalidf("分类 %s 下的建议没有标签名, 无法入库", categoryName)
	}

	category, err := s.categorySvc.FindByName(categoryName)
	if err != nil {
		return nil, err
	}
	if category == nil {
		return nil, serr.NotFoundf("分类项 '%s' 不存在，请先创建分类项", categoryName)
	}

	tag, err := s.tagSvc.FindTagInCategory(category.CategoryID, tagName)
	if err != nil {
		return nil, err
	}
	if tag != nil {
		return tag, nil
	}

	tag, err = s.tagSvc.AddTag(category.CategoryID, tagName, "", 0)
	if err == nil {
		return tag, nil
	}
	// Re-query on any AddTag error instead of matching wording; reuse a concurrent insert.
	reused, findErr := s.tagSvc.FindTagInCategory(category.CategoryID, tagName)
	if findErr == nil && reused != nil {
		return reused, nil
	}
	return nil, err
}

func (s *Service) pendingSuggestion(id uint) (*model.AISuggestion, *Failure, error) {
	suggestion, err := s.aiRepo.FindSuggestion(id)
	if err != nil {
		return nil, nil, fmt.Errorf("读取建议 %d 失败: %w", id, err)
	}
	if suggestion == nil {
		return nil, &Failure{ID: id, Code: FailMissing, Msg: msgMissingSuggestion}, nil
	}
	if suggestion.ReviewStatus != ReviewPending {
		return nil, &Failure{ID: id, Code: FailReviewed, Msg: msgAlreadyReviewed}, nil
	}
	return suggestion, nil, nil
}
