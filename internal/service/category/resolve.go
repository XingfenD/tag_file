package category

import (
	"fmt"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/reference"
	"github.com/XingfenD/tag_file/internal/service/serr"
)

type AmbiguousCategoryError struct {
	Text       string
	Candidates []model.TagCategory
}

func (e *AmbiguousCategoryError) Error() string {
	return fmt.Sprintf("分类项 %q 存在多个匹配", e.Text)
}
func (e *AmbiguousCategoryError) Unwrap() error { return serr.Invalid }

func (s *Service) ResolveCategoryID(ref reference.Selector) (uint, error) {
	if ref.ID != 0 {
		c, err := s.FindByID(ref.ID)
		if err != nil {
			return 0, err
		}
		if !ref.Matches(c.CategoryID, c.CategoryName) {
			return 0, serr.Invalidf("分类项条件与 ID %d 不符", ref.ID)
		}
		return c.CategoryID, nil
	}
	rows, err := s.categoryRepo.FindByNameOrID(ref.Label(), ref.NumericID())
	if err != nil {
		return 0, err
	}
	matches := rows[:0]
	for _, c := range rows {
		if ref.Matches(c.CategoryID, c.CategoryName) {
			matches = append(matches, c)
		}
	}
	switch len(matches) {
	case 0:
		return 0, serr.NotFoundf("没有符合条件的分类项 %q", ref.Label())
	case 1:
		return matches[0].CategoryID, nil
	default:
		return 0, &AmbiguousCategoryError{Text: ref.Label(), Candidates: matches}
	}
}
