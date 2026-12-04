package ai

import (
	"fmt"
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

// UpdateSuggestion 只重写生效值（Final*）；raw 列由识别管线一次性写入、此后从不改写，
// 供对比。已通过/已拒绝的行不可编辑——Final* 指向真实关联。空白在写入时
// 修剪；resolveOrCreateTag 因此只在判空处 trim，不改写查建用的原串。
func (s *Service) UpdateSuggestion(id uint, categoryName, tagName, tagValue string) error {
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
	affected, err := s.aiRepo.UpdateSuggestion(suggestion).SetFinal(categoryName, tagName, tagValue).IfPending().Exec()
	if err != nil {
		return fmt.Errorf("更新建议 %d 失败: %w", id, err)
	}
	if affected == 0 {
		return serr.Conflictf("建议 %d 已审核, 不能再修改生效值", id)
	}
	s.notifyChange()
	return nil
}

// Approve 批量入库：按需要建标签、把值挂到文件、把审核行落成 approved。
// 单条失败只记 Failure 不中断——审阅者是手选的行，必须逐条点名没落库的。
// 重跑安全：已 approved 的行只读，已存在的关联跳过（见 alreadyTagged），
// TagCnt 不会双计。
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
			failures = append(failures, Failure{ID: id, Code: FailFailed, Msg: err.Error()})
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
			failures = append(failures, Failure{ID: id, Code: FailFailed, Msg: fmt.Sprintf("写入审核结果失败: %v", err)})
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

// approveSuggestion files one row as a single transaction: the term, its
// association (with the counter it moves) and the review record commit
// together. A failure anywhere leaves the suggestion pending with nothing
// half-filed, so re-running the batch is always safe.
func (s *Service) approveSuggestion(suggestion *model.AISuggestion) error {
	return s.aiRepo.Transaction(func(tx *gorm.DB) error {
		return s.WithTx(tx).fileSuggestion(suggestion)
	})
}

// fileSuggestion is one row's way through the gate, in the order the effects
// depend on: file → term → existing association → association → review record.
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
		return fmt.Errorf("读取文件 %d 失败: %w", suggestion.FileID, err)
	}
	if file == nil {
		// The row outlived its file (deleted or unindexed since recognition).
		return fmt.Errorf("文件 %d 已不在库里, 无法关联标签", suggestion.FileID)
	}

	tag, err := s.resolveOrCreateTag(suggestion.FinalCategoryName, suggestion.FinalTagName)
	if err != nil {
		return err
	}

	value := suggestion.FinalValue
	associated, err := s.alreadyTagged(file.FileID, tag.TagID, value)
	if err != nil {
		return fmt.Errorf("检查 %s 的已有标签失败: %w", file.FilePath, err)
	}
	if !associated {
		// TagFile owns the association and the redundant File.TagCnt counter, so
		// neither is touched here. Its error is the reviewer's message.
		if err := s.fileSvc.TagFile(file.FilePath, tag.TagID, value); err != nil {
			return err
		}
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

// alreadyTagged 判断默认组是否已持有该 (tag, value)：TagFile 对"已存在"报
// 错误且只在成功时加 TagCnt，预检让半完成的重审批正常收口而非误报失败。
// 判定只限 TagFile 写入的默认组，扩大到手工组会错关审核而标签没进默认组。
func (s *Service) alreadyTagged(fileID, tagID uint, tagValue string) (bool, error) {
	return s.fileSvc.HasTagValueInDefaultGroup(fileID, tagID, tagValue)
}

// resolveOrCreateTag 在分类内复用同名标签（跨层级、取最小 id），没有就经
// tagSvc.AddTag 建根标签——唯一强制服务层规则的路径。不跨分类借标签、
// 分类缺失只报错不自动建、全程不碰 TagValue 字典。
func (s *Service) resolveOrCreateTag(categoryName, tagName string) (*model.Tag, error) {
	if strings.TrimSpace(categoryName) == "" {
		return nil, fmt.Errorf("建议 %s 的生效分类为空, 请先在审核时补上分类", tagName)
	}
	if strings.TrimSpace(tagName) == "" {
		return nil, fmt.Errorf("分类 %s 下的建议没有标签名, 无法入库", categoryName)
	}

	tag, err := s.findTag(categoryName, tagName)
	if err != nil {
		return nil, err
	}
	if tag != nil {
		return tag, nil
	}

	tag, err = s.tagSvc.AddTag(categoryName, tagName, "", "")
	if err == nil {
		return tag, nil
	}
	// AddTag 失败一律在分类内重查：并发已写入就复用那行，不按「已存在」
	// 措辞匹配（措辞一改即失效）；重查查不到行时上抛原始 AddTag 错误。
	reused, findErr := s.findTag(categoryName, tagName)
	if findErr == nil && reused != nil {
		return reused, nil
	}
	return nil, err
}

// findTag is the category-scoped lookup resolveOrCreateTag needs twice: before
// creating a term and again when the creation was refused. It reports "no such tag"
// as (nil, nil) and only returns an error when the category itself cannot be read.
func (s *Service) findTag(categoryName, tagName string) (*model.Tag, error) {
	return s.tagSvc.FindByCategoryNameAndName(categoryName, tagName)
}

// pendingSuggestion is the gate both batch operations run through: the row must
// exist and still be unreviewed. Exactly one of the suggestion and the Failure
// is non-nil unless the read itself broke, which is the third value and ends
// the batch.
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
