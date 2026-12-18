package tag

import (
	"log"

	"github.com/XingfenD/tag_file/internal/constant"
	"github.com/XingfenD/tag_file/internal/model"
)

// TagPathsByIDs builds the display path ("父 / 子") for each requested tag id in
// memory; missing ids map to "?", dangling parents fall back to the tag's own
// name, chains deeper than constant.TagDepthLimit truncate with "...", and empty
// ids return nil.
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
// walk at constant.TagDepthLimit so cycles terminate.
func tagPath(tagID uint, idToTag map[uint]*model.Tag, depth int) string {
	if depth > constant.TagDepthLimit {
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
