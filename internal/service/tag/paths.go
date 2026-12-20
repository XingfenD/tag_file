package tag

import (
	"fmt"
	"log"
)

// TagPathsByIDs resolves the display path ("父 / 子") for each requested id via
// one TagIndex; missing ids map to "?", orphans and broken cycles start at their
// display root, deep chains truncate with "...", and empty ids return nil.
func (s *Service) TagPathsByIDs(ids []uint) (map[uint]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	tags, err := s.tagRepo.FindWithAncestors(ids)
	if err != nil {
		log.Printf("[tag] TagPathsByIDs: find ancestors: %v", err)
		return nil, fmt.Errorf("查询标签路径失败: %w", err)
	}
	return NewTagIndex(tags).Paths(ids), nil
}
