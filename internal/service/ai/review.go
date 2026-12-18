package ai

import (
	"fmt"
	"log"
	"strings"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/serr"
	"gorm.io/gorm"
)

// Failure 是 approve/reject 信封 failures 数组的条目：json 标签即线协议，
// Code 供机器分支，Msg 是可改的人类措辞。批次调用本身返回的 error 只描述
// 整批不可用的操作失败；条目级失败只记 Failure，不中断、无事务回滚。
type Failure struct {
	ID   uint   `json:"id"`
	Code string `json:"code"`
	Msg  string `json:"msg"`
}

// Failure codes: two refusals of the shared gate and everything else that kept
// a row from landing.
const (
	FailMissing  = "missing"
	FailReviewed = "reviewed"
	FailFailed   = "failed"
)

// The two reasons an id is refused before any work is done. Kept as constants
// because Approve and Reject must word the same gate the same way.
const (
	msgMissingSuggestion = "建议不存在"
	msgAlreadyReviewed   = "建议已审核"
)

// UpdateSuggestion 只重写生效值（Final*）与审核人指定的标签 id（nil = 未指定，通过时
// 按名解析）；raw 列从不改写，已审核的行不可编辑，空白在写入时修剪。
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
	categoryName = strings.TrimSpace(categoryName)
	tagName = strings.TrimSpace(tagName)
	tagValue = strings.TrimSpace(tagValue)
	// The check above is only the friendly path; IfPending makes the write
	// itself refuse a row another reviewer closed in between.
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

// failureOf keeps classified wording public and hides everything else behind
// the generic message while logging the detail server-side.
func failureOf(id uint, err error) Failure {
	if _, msg, ok := serr.Classify(err); ok {
		return Failure{ID: id, Code: FailFailed, Msg: msg}
	}
	log.Printf("[ai] suggestion %d: %v", id, err)
	return Failure{ID: id, Code: FailFailed, Msg: serr.InternalMessage}
}

// Approve 批量入库：按需要建标签、把值挂到文件、把审核行落成 approved。
// 单条失败只记 Failure 不中断——审阅者是手选的行，必须逐条点名没落库的。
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

// Reject closes a batch of suggestions as rejected. It touches the review row and
// nothing else: a rejected term does not enter the tag library, the file and the
// preset value dictionary alike.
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
		// approved_tag_id is written as NULL on purpose: the row records that a
		// human said no, not which tag they said no to.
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

// WithTx returns the same service bound to tx. The file and tag services it
// delegates to are bound too, so one approval's tag, association, counter and
// review row share the caller's transaction.
func (s *Service) WithTx(tx *gorm.DB) *Service {
	clone := *s
	clone.aiRepo = s.aiRepo.WithTx(tx)
	clone.fileSvc = s.fileSvc.WithTx(tx)
	clone.tagSvc = s.tagSvc.WithTx(tx)
	return &clone
}

// approveSuggestion files one row in a single transaction: term, association
// and review record commit together; failure leaves the suggestion pending with
// nothing half-filed, so re-running the batch is safe.
func (s *Service) approveSuggestion(suggestion *model.AISuggestion) error {
	return s.aiRepo.Transaction(func(tx *gorm.DB) error {
		return s.WithTx(tx).fileSuggestion(suggestion)
	})
}

// fileSuggestion is one row's way through the gate, in the order the effects
// depend on: file → term → association → review record.
func (s *Service) fileSuggestion(suggestion *model.AISuggestion) error {
	// Re-read inside the transaction: Final* is what gets filed, and a
	// concurrent UpdateSuggestion between the batch gate and here would leave
	// the suggestion and the tag disagreeing.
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

	// The association rides the unique index: a repeat lands as added=false
	// and leaves File.TagCnt alone, so re-approving needs no pre-check.
	if _, err := s.fileSvc.EnsureTagInDefaultGroup(file.FileID, tag.TagID, suggestion.FinalValue); err != nil {
		return err
	}

	affected, err := s.aiRepo.UpdateSuggestion(suggestion).SetReview(ReviewApproved, &tag.TagID).IfPending().Exec()
	if err != nil {
		return fmt.Errorf("写入审核结果失败: %w", err)
	}
	if affected == 0 {
		// Another reviewer closed this row between the gate and the write: the
		// transaction rolls the filing back instead of approving twice.
		return serr.Conflictf("%s, 请刷新后重试", msgAlreadyReviewed)
	}
	return nil
}

// resolveReviewTag 优先按审核人指定的标签 id 入库，没有指定才按名解析；指定的标签
// 必须仍在且属于建议的生效分类。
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

// resolveOrCreateTag 在分类内复用同名标签，没有就经 tagSvc.AddTag 建根标签——
// 唯一强制服务层规则的路径。同名标签跨父级重复时按歧义报错，不任取其一。
// 不跨分类借标签、分类缺失只报错不自动建、全程不碰 TagValue 字典。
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
	// AddTag 失败一律在分类内重查：并发已写入就复用那行，不按「已存在」
	// 措辞匹配（措辞一改即失效）；重查查不到行时上抛原始 AddTag 错误。
	reused, findErr := s.tagSvc.FindTagInCategory(category.CategoryID, tagName)
	if findErr == nil && reused != nil {
		return reused, nil
	}
	return nil, err
}

// pendingSuggestion is the gate both batch operations run through: the row must
// exist and still be unreviewed; the third return value reports a broken read.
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
