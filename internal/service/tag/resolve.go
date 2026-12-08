package tag

import (
	"fmt"
	"strconv"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/serr"
)

// ResolveTagID turns a user-supplied tag reference (id or name) into a tag id.
// Numeric input passes through unchecked; a name must match exactly one tag,
// otherwise the error lists every match with its category so the caller can
// disambiguate by id.
func (s *Service) ResolveTagID(input string) (uint, error) {
	id, err := strconv.ParseUint(input, 10, 64)
	if err == nil {
		return uint(id), nil
	}
	tag, err := s.tagByNameStrict(input)
	if err != nil {
		return 0, err
	}
	return tag.TagID, nil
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
	paths := s.TagPathsByIDs(ids)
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
