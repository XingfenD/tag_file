package taggroup

import (
	"errors"

	"github.com/XingfenD/tag_file/internal/model"
	"gorm.io/gorm"
)

func (r *Repository) CreateGroup(group *model.TagGroup) error {
	return r.db.Create(group).Error
}

// groupInsertChunk keeps one statement under SQLite's bound-variable limit.
const groupInsertChunk = 500

func (r *Repository) CreateGroupsBatch(groups []model.TagGroup) error {
	for start := 0; start < len(groups); start += groupInsertChunk {
		end := min(start+groupInsertChunk, len(groups))
		chunk := groups[start:end]
		if err := r.db.Create(&chunk).Error; err != nil {
			return err
		}
	}
	return nil
}

// DeleteGroup removes the group together with its tag associations, and takes
// the removed rows out of File.TagCnt — that counter is denormalised, so
// skipping it leaves files advertising tags they no longer carry.
func (r *Repository) DeleteGroup(groupID uint) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		type fileDelta struct {
			FileID uint `gorm:"column:file_id"`
			Rows   int  `gorm:"column:n"`
		}
		var deltas []fileDelta
		if err := tx.Model(&model.TagGroupTag{}).
			Select("file_id, COUNT(*) AS n").
			Where("group_id = ?", groupID).
			Group("file_id").
			Scan(&deltas).Error; err != nil {
			return err
		}

		if err := tx.Where("group_id = ?", groupID).Delete(&model.TagGroupTag{}).Error; err != nil {
			return err
		}
		if err := tx.Delete(&model.TagGroup{}, groupID).Error; err != nil {
			return err
		}

		for _, d := range deltas {
			if err := tx.Model(&model.File{}).Where("file_id = ?", d.FileID).
				UpdateColumn("tag_cnt", gorm.Expr("MAX(tag_cnt - ?, 0)", d.Rows)).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// DefaultGroupPair maps file_id -> default group.
type DefaultGroupPair struct {
	FileID    uint
	GroupID   uint
	GroupName string
}

// FindDefaultGroupsBatch loads default groups for multiple files in a single query.
func (r *Repository) FindDefaultGroupsBatch(fileIDs []uint) ([]DefaultGroupPair, error) {
	if len(fileIDs) == 0 {
		return nil, nil
	}
	var rows []DefaultGroupPair
	err := r.db.Table("tag_groups").
		Select("file_id, group_id, group_name").
		Where("file_id IN (?) AND is_default = ?", fileIDs, true).
		Find(&rows).Error
	return rows, err
}

// TagsByGroupIDs loads tags for multiple groups in a single query.
// Returns map[groupID] -> []Tag. A tag applied with several values appears
// once per group: the association rows differ, the tag does not.
func (r *Repository) TagsByGroupIDs(groupIDs []uint) (map[uint][]model.Tag, error) {
	if len(groupIDs) == 0 {
		return nil, nil
	}
	type row struct {
		GroupID uint
		model.Tag
	}
	var rows []row
	err := r.db.Table("tags").
		Select("tag_group_tags.group_id, tags.*").
		Joins("JOIN tag_group_tags ON tag_group_tags.tag_id = tags.tag_id").
		Where("tag_group_tags.group_id IN (?)", groupIDs).
		Group("tag_group_tags.group_id, tags.tag_id").
		Preload("Category").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	m := make(map[uint][]model.Tag)
	for _, r := range rows {
		m[r.GroupID] = append(m[r.GroupID], r.Tag)
	}
	return m, nil
}

func (r *Repository) FindDefaultGroup(fileID uint) (*model.TagGroup, error) {
	var group model.TagGroup
	err := r.db.Where("file_id = ? AND is_default = ?", fileID, true).First(&group).Error
	return groupOrNil(&group, err)
}

func (r *Repository) FindGroupByID(groupID uint) (*model.TagGroup, error) {
	var group model.TagGroup
	err := r.db.First(&group, groupID).Error
	return groupOrNil(&group, err)
}

func (r *Repository) FindGroupByName(fileID uint, name string) (*model.TagGroup, error) {
	var group model.TagGroup
	err := r.db.Where("file_id = ? AND group_name = ?", fileID, name).First(&group).Error
	return groupOrNil(&group, err)
}

// groupOrNil keeps the repository-wide not-found contract: a missing row is
// (nil, nil), every other error is returned untouched.
func groupOrNil(group *model.TagGroup, err error) (*model.TagGroup, error) {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return group, nil
}

func (r *Repository) FindGroups(fileID uint) ([]model.TagGroup, error) {
	var groups []model.TagGroup
	err := r.db.Where("file_id = ?", fileID).Order("group_id").Find(&groups).Error
	return groups, err
}

// FindGroupsWithCounts returns all groups for a file with tag counts in a single query.
func (r *Repository) FindGroupsWithCounts(fileID uint) ([]struct {
	Group    model.TagGroup
	TagCount int64
}, error) {
	type result struct {
		model.TagGroup
		TagCount int64
	}
	var rows []result
	err := r.db.Table("tag_groups").
		Select("tag_groups.*, COALESCE(COUNT(tag_group_tags.id), 0) AS tag_count").
		Joins("LEFT JOIN tag_group_tags ON tag_group_tags.group_id = tag_groups.group_id").
		Where("tag_groups.file_id = ?", fileID).
		Group("tag_groups.group_id").
		Order("tag_groups.group_id").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]struct {
		Group    model.TagGroup
		TagCount int64
	}, len(rows))
	for i, r := range rows {
		out[i].Group = r.TagGroup
		out[i].TagCount = r.TagCount
	}
	return out, nil
}

type GroupUpdateOperation struct {
	repo  *Repository
	group *model.TagGroup
	cols  []string
}

func (r *Repository) UpdateGroup(group *model.TagGroup) *GroupUpdateOperation {
	return &GroupUpdateOperation{repo: r, group: group}
}

func (op *GroupUpdateOperation) SetName(v string) *GroupUpdateOperation {
	op.cols = append(op.cols, "group_name")
	op.group.GroupName = v
	return op
}

func (op *GroupUpdateOperation) Exec() error {
	if len(op.cols) == 0 {
		return op.repo.db.Save(op.group).Error
	}
	return op.repo.db.Model(op.group).Select(op.cols).Updates(*op.group).Error
}
