package tag

import (
	"fmt"
	"log"
	"strconv"
	"strings"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/reference"
	"github.com/XingfenD/tag_file/internal/service/serr"
)

func (s *Service) ResolveTagIDByName(name string) (uint, error) {
	t, err := s.ResolveTag(reference.Selector{Name: name}, 0)
	if err != nil {
		return 0, err
	}
	return t.TagID, nil
}

// A zero category ID allows matches across all categories.
func (s *Service) ResolveTag(ref reference.Selector, categoryID uint) (*model.Tag, error) {
	if ref.ID != 0 {
		t, err := s.FindByID(ref.ID)
		if err != nil {
			return nil, err
		}
		if (categoryID != 0 && categoryID != t.CategoryID) || !ref.Matches(t.TagID, t.TagName) {
			return nil, serr.Invalidf("标签条件与 ID %d 不符", ref.ID)
		}
		return t, nil
	}
	tags, err := s.tagRepo.FindByNameOrID(ref.Label(), ref.NumericID())
	if err != nil {
		return nil, err
	}
	matches := tags[:0]
	for _, t := range tags {
		if (categoryID == 0 || categoryID == t.CategoryID) && ref.Matches(t.TagID, t.TagName) {
			matches = append(matches, t)
		}
	}
	switch len(matches) {
	case 0:
		return nil, serr.NotFoundf("没有符合条件的标签 %q", ref.Label())
	case 1:
		return &matches[0], nil
	default:
		return nil, s.ambiguousTagError(ref.Label(), matches)
	}
}

// FindTagInCategory resolves one tag name inside one category: (nil, nil) when
// there is none, and the same ambiguity error as the global lookup when the
// name repeats under several parents of that category.
func (s *Service) FindTagInCategory(categoryID uint, tagName string) (*model.Tag, error) {
	tags, err := s.tagRepo.Find().ByNameAndCategory(tagName, categoryID).Preload("Category").All()
	if err != nil {
		log.Printf("[tag] FindTagInCategory: %v", err)
		return nil, fmt.Errorf("查询标签失败: %w", err)
	}
	switch len(tags) {
	case 0:
		return nil, nil
	case 1:
		return &tags[0], nil
	default:
		return nil, s.ambiguousTagError(tagName, tags)
	}
}

type AmbiguousTagCandidate struct {
	ID       uint
	Name     string
	Category string
	Path     string
}

// AmbiguousTagError retains every candidate so callers can offer explicit IDs.
type AmbiguousTagError struct {
	Name       string
	Candidates []AmbiguousTagCandidate
}

func (e *AmbiguousTagError) Error() string {
	ids := make([]string, 0, len(e.Candidates))
	for _, c := range e.Candidates {
		ids = append(ids, strconv.FormatUint(uint64(c.ID), 10))
	}
	return fmt.Sprintf("标签 '%s' 存在多个匹配 (ID: %s)，请用 ID 指定", e.Name, strings.Join(ids, ", "))
}

func (e *AmbiguousTagError) Unwrap() error { return serr.Invalid }

func (s *Service) ambiguousTagError(name string, tags []model.Tag) error {
	ids := make([]uint, 0, len(tags))
	for _, t := range tags {
		ids = append(ids, t.TagID)
	}
	paths, err := s.TagPathsByIDs(ids)
	if err != nil {
		return err
	}
	candidates := make([]AmbiguousTagCandidate, 0, len(tags))
	for _, t := range tags {
		candidates = append(candidates, AmbiguousTagCandidate{
			ID:       t.TagID,
			Name:     t.TagName,
			Category: t.Category.CategoryName,
			Path:     paths[t.TagID],
		})
	}
	return &AmbiguousTagError{Name: name, Candidates: candidates}
}
