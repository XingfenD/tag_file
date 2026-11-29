package tag

import (
	"log"

	"github.com/XingfenD/tag_file/internal/model"
)

// TagPathsByIDs builds the display path ("父 / 子") for each requested tag id.
// All tags are loaded once and traversed in memory, per the tree convention.
// A missing id maps to "?"; a tag whose parent id dangles in the row falls
// back to its own name; chains deeper than 20 (covering cycles) truncate with
// a "..." prefix. Empty ids return a nil map.
func (s *Service) TagPathsByIDs(ids []uint) map[uint]string {
	if len(ids) == 0 {
		return nil
	}
	tags, _, err := s.tagRepo.List().Plain().Exec()
	if err != nil {
		log.Printf("[tag] TagPathsByIDs: list tags: %v", err)
		return nil
	}
	idToTag := make(map[uint]*model.Tag, len(tags))
	for i := range tags {
		t := tags[i]
		idToTag[t.TagID] = &t
	}
	paths := make(map[uint]string, len(ids))
	for _, id := range ids {
		paths[id] = tagPath(id, idToTag, 0)
	}
	return paths
}

// tagPath recursively joins a tag's name onto its parent chain. Depth caps the
// walk at 20 so cycles terminate.
func tagPath(tagID uint, idToTag map[uint]*model.Tag, depth int) string {
	if depth > 20 {
		return "..."
	}
	t, ok := idToTag[tagID]
	if !ok {
		return "?"
	}
	if t.ParentID == nil {
		return t.TagName
	}
	parent, ok := idToTag[*t.ParentID]
	if !ok {
		return t.TagName
	}
	return tagPath(parent.TagID, idToTag, depth+1) + " / " + t.TagName
}
