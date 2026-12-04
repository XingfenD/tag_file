package ai

import (
	"fmt"
	"strings"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/serr"
	"gorm.io/gorm"
)

// Failure is one id of a batch review call that did not land, plus a
// human-readable reason. The HTTP API serializes this struct verbatim into
// the `failures` array of POST /api/ai/suggestions/approve and /reject, so the
// json tags are those endpoints' wire contract.
//
// The error a batch call returns last describes the operation, not an item: it
// is non-nil only when nothing about the batch can be told (a read that
// failed, not a read that found nothing). Then the walk stops and everything
// already landed is still reported — there is no transaction here.
type Failure struct {
	ID  uint   `json:"id"`
	Msg string `json:"msg"`
}

// The two reasons an id is refused before any work is done. Kept as constants
// because Approve and Reject must word the same gate the same way.
const (
	msgMissingSuggestion = "建议不存在"
	msgAlreadyReviewed   = "建议已审核"
)

// UpdateSuggestion rewrites the effective (Final*) values of one pending
// suggestion without touching what the model said: the raw
// CategoryName/TagName/TagValue columns are written once by the recognition
// pipeline and never again, so the comparison stays possible. An approved or
// rejected row is not editable — its Final* values describe a real
// association, and editing them would make the row lie about what was filed.
//
// Trimming happens here, at write time: what is stored is the single source of
// truth for whitespace, and the pipeline's parser trims too, so no padded
// string reaches the database. resolveOrCreateTag accordingly trims only
// inside its emptiness guards and never rewrites the string it looks a tag up
// or creates a tag under (see there).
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

// Approve files a batch of suggestions into the tag library: create the term
// if needed, associate the value with the file, close the review row as
// approved.
//
// One bad id never drags the batch down: every per-item problem is collected
// as a Failure and the walk continues, because the reviewer selected these
// rows by hand and must be told which ones did not land.
//
// Re-running a half-finished batch is safe: approving an already-approved row
// only reads it, and a row whose association already exists skips it (see
// alreadyTagged), so File.TagCnt is never double-counted.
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
			failures = append(failures, Failure{ID: id, Msg: err.Error()})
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
			failures = append(failures, Failure{ID: id, Msg: fmt.Sprintf("写入审核结果失败: %v", err)})
			continue
		}
		if affected == 0 {
			failures = append(failures, Failure{ID: id, Msg: msgAlreadyReviewed})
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
	associated, err := s.alreadyTagged(file.FilePath, tag.TagID, value)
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

// alreadyTagged reports whether the file's default tag group already holds this
// exact (tag, value) pair. The check exists because TagFile answers "already
// associated" with an error and only increments File.TagCnt on success:
// without this pre-check, re-approving a suggestion that is still pending but
// already filed would surface as a spurious failure instead of closing the
// review row. It is deliberately not treated as the dedupe.
//
// It is scoped to the default group — the group TagFile writes into — rather
// than all of the file's groups: a pair that exists only in some hand-made
// group would otherwise skip TagFile and close the suggestion as approved
// while the tag never reached the default group and TagCnt never moved.
func (s *Service) alreadyTagged(filePath string, tagID uint, tagValue string) (bool, error) {
	groups, err := s.fileSvc.ListGroups(filePath)
	if err != nil {
		return false, err
	}
	var groupID uint
	for _, group := range groups {
		if group.IsDefault {
			groupID = group.GroupID
			break
		}
	}
	// groupID doubles as the "found" flag: TagGroup.GroupID is an autoincrement
	// key starting at 1, so 0 can only mean "no default group in this list" —
	// do not "simplify" the loop into a range check against that sentinel.
	if groupID == 0 {
		// No default group yet means the file cannot have been tagged in one;
		// TagFile creates the group lazily, so this is not an error.
		return false, nil
	}

	assoc, _, err := s.fileSvc.ListFileTagsByGroup(filePath, groupID, 0, 0)
	if err != nil {
		return false, err
	}
	for _, item := range assoc {
		if item.TagID == tagID && item.TagValue == tagValue {
			return true, nil
		}
	}
	return false, nil
}

// resolveOrCreateTag turns the reviewer's effective category and term into a
// real tag: reuse the tag of that name inside that category when one exists,
// otherwise create one through tagSvc.AddTag — the one path enforcing the
// service-layer uniqueness rules — as a root, with no description or parent.
// The match is category-scoped (borrowing another category's same-named tag
// would file the association under a taxonomy the reviewer did not choose) and
// spans hierarchy levels, lowest id winning. A missing category is reported,
// never auto-created, and nothing here touches the TagValue dictionary.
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
	// Somebody else filed the term between the lookup and the insert. Any
	// AddTag error earns a category-scoped re-query rather than an
	// error-string match on 「已存在」 (which would go stale the day the tag
	// service reworded it): findTag can only return a row that actually is
	// (categoryName, tagName), so a row that did land is reused, while every
	// error that leaves no such row behind — a duplicate from another
	// category, a broken read — lets the ORIGINAL AddTag error reach the
	// reviewer.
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
		return nil, &Failure{ID: id, Msg: msgMissingSuggestion}, nil
	}
	if suggestion.ReviewStatus != ReviewPending {
		return nil, &Failure{ID: id, Msg: msgAlreadyReviewed}, nil
	}
	return suggestion, nil, nil
}
