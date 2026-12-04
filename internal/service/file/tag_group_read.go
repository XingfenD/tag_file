package file

import (
	"fmt"

	"github.com/XingfenD/tag_file/internal/model"
)

// DefaultGroupIDs maps each file to its default group ID for batch reads.
func (s *Service) DefaultGroupIDs(fileIDs []uint) (map[uint]uint, error) {
	groups, err := s.tagGroupRepo.FindDefaultGroupsBatch(fileIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[uint]uint, len(groups))
	for _, g := range groups {
		out[g.FileID] = g.GroupID
	}
	return out, nil
}

// TagsByGroupIDs batch-loads applied tags keyed by group ID.
func (s *Service) TagsByGroupIDs(groupIDs []uint) (map[uint][]model.Tag, error) {
	return s.tagGroupRepo.TagsByGroupIDs(groupIDs)
}

// FileTagValuesByFileGroup batch-loads applied tag values, keeping only rows
// from each file's own group (the caller supplies the file → group map).
func (s *Service) FileTagValuesByFileGroup(fileIDs []uint, groupIDByFile map[uint]uint) (map[uint]map[uint][]string, error) {
	return s.tagGroupRepo.FileTagValuesByFileGroup(fileIDs, groupIDByFile)
}

// HasTagValueInDefaultGroup reports whether the file's default group already
// holds this exact (tag, value) pair. A missing default group means nothing
// was tagged there.
func (s *Service) HasTagValueInDefaultGroup(fileID, tagID uint, tagValue string) (bool, error) {
	group, err := s.tagGroupRepo.FindDefaultGroup(fileID)
	if err != nil {
		return false, fmt.Errorf("查询默认标签组失败: %w", err)
	}
	if group == nil {
		return false, nil
	}
	return s.tagGroupRepo.HasTagValue(group.GroupID, tagID, tagValue)
}
