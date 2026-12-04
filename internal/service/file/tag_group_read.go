package file

import (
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
