package tag

import (
	"log"
)

// TagPathsByIDs resolves the display path ("父 / 子") for each requested id via
// one TagIndex; missing ids map to "?", orphans and broken cycles start at their
// display root, deep chains truncate with "...", and empty ids return nil.
func (s *Service) TagPathsByIDs(ids []uint) map[uint]string {
	if len(ids) == 0 {
		return nil
	}
	tags, err := s.tagRepo.ListTreeRows(0)
	if err != nil {
		log.Printf("[tag] TagPathsByIDs: list tags: %v", err)
		return nil
	}
	return NewTagIndex(tags).Paths(ids)
}
