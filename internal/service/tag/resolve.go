package tag

import (
	"fmt"
	"log"
	"strconv"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/serr"
)

// ResolveTagIDByName turns a tag name into its id. Nested names repeat across
// parents, so a miss answers NotFound and multiple matches an ambiguity error
// listing every candidate; a caller that wants an id passes the id itself.
func (s *Service) ResolveTagIDByName(name string) (uint, error) {
	tag, err := s.tagByNameStrict(name)
	if err != nil {
		return 0, err
	}
	return tag.TagID, nil
}

// tagByNameStrict resolves a tag by name without picking blindly: nested names
// repeat across parents, so a miss answers NotFound and multiple matches an
// ambiguity error; the returned tag carries its preloaded Category.
func (s *Service) tagByNameStrict(name string) (*model.Tag, error) {
	tags, err := s.tagRepo.Find().ByName(name).Preload("Category").All()
	if err != nil {
		log.Printf("[tag] find by name: %v", err)
		return nil, fmt.Errorf("查询标签失败: %w", err)
	}
	switch len(tags) {
	case 0:
		return nil, serr.NotFoundf("标签 '%s' 不存在", name)
	case 1:
		return &tags[0], nil
	default:
		return nil, s.ambiguousTagError(name, tags)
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

// AmbiguousTagCandidate identifies one of the same-name tags a by-name lookup
// could not narrow to a single row.
type AmbiguousTagCandidate struct {
	ID       uint
	Name     string
	Category string
	Path     string
}

// AmbiguousTagError is the structured ambiguity answer of a by-name tag
// lookup: presentation (candidate table, retry hints) is the caller's job.
// It chains to serr.Invalid so HTTP status mapping stays unchanged.
type AmbiguousTagError struct {
	Name       string
	Candidates []AmbiguousTagCandidate
}

func (e *AmbiguousTagError) Error() string {
	ids := make([]string, 0, len(e.Candidates))
	for _, c := range e.Candidates {
		ids = append(ids, strconv.FormatUint(uint64(c.ID), 10))
	}
	return fmt.Sprintf("标签 '%s' 存在多个匹配 (ID: %s)，请用 ID 指定", e.Name, joinComma(ids))
}

func (e *AmbiguousTagError) Unwrap() error { return serr.Invalid }

func joinComma(items []string) string {
	out := ""
	for i, s := range items {
		if i > 0 {
			out += ", "
		}
		out += s
	}
	return out
}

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
