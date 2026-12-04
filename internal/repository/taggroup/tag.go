package taggroup

import (
	"github.com/XingfenD/tag_file/internal/model"
	sharedrepo "github.com/XingfenD/tag_file/internal/repository/repo"
	"gorm.io/gorm/clause"
)

func (r *Repository) AddTag(groupID uint, fileID uint, tagID uint, tagValue string) error {
	t := model.TagGroupTag{GroupID: groupID, FileID: fileID, TagID: tagID, TagValue: tagValue}
	return r.db.Create(&t).Error
}

// AddTagIdempotent inserts one association and reports whether the row
// landed; a repeat of the unique (group_id, tag_id, tag_value) index is
// absorbed by ON CONFLICT DO NOTHING instead of pre-checked with a SELECT.
func (r *Repository) AddTagIdempotent(groupID, fileID, tagID uint, tagValue string) (bool, error) {
	t := model.TagGroupTag{GroupID: groupID, FileID: fileID, TagID: tagID, TagValue: tagValue}
	res := r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "group_id"}, {Name: "tag_id"}, {Name: "tag_value"}},
		DoNothing: true,
	}).Create(&t)
	return res.RowsAffected == 1, res.Error
}

func (r *Repository) HasTagValue(groupID uint, tagID uint, tagValue string) (bool, error) {
	var count int64
	err := r.db.Model(&model.TagGroupTag{}).Where("group_id = ? AND tag_id = ? AND tag_value = ?", groupID, tagID, tagValue).Count(&count).Error
	return count > 0, err
}

func (r *Repository) GetTags(groupID uint) ([]model.Tag, error) {
	var tags []model.Tag
	err := r.db.Preload("Category").
		Joins("JOIN tag_group_tags ON tag_group_tags.tag_id = tags.tag_id").
		Where("tag_group_tags.group_id = ?", groupID).
		Group("tags.tag_id").
		Find(&tags).Error
	return tags, err
}

func (r *Repository) GetFileTags(fileID uint, offset, limit int) ([]model.TagGroupTag, int64, error) {
	return sharedrepo.Page[model.TagGroupTag](
		r.db.Model(&model.TagGroupTag{}).Where("file_id = ?", fileID),
		r.db.Preload("Tag.Category").Preload("Group").Where("file_id = ?", fileID),
		"id", offset, limit)
}

func (r *Repository) GetFileTagsByGroup(fileID uint, groupID uint, offset, limit int) ([]model.TagGroupTag, int64, error) {
	cond := "file_id = ? AND group_id = ?"
	return sharedrepo.Page[model.TagGroupTag](
		r.db.Model(&model.TagGroupTag{}).Where(cond, fileID, groupID),
		r.db.Preload("Tag.Category").Preload("Group").Where(cond, fileID, groupID),
		"id", offset, limit)
}

// GetFileTagValues loads the non-empty values of one file scoped to one group.
// Values assigned in another group must never surface here: the tag list shown
// next to them belongs to that group only.
func (r *Repository) GetFileTagValues(fileID, groupID uint) (map[uint][]string, error) {
	var fts []model.TagGroupTag
	err := r.db.Where("file_id = ? AND group_id = ? AND tag_value != ''", fileID, groupID).Find(&fts).Error
	if err != nil {
		return nil, err
	}
	m := make(map[uint][]string)
	for _, ft := range fts {
		m[ft.TagID] = append(m[ft.TagID], ft.TagValue)
	}
	return m, nil
}

// FileTagValuesByFileGroup loads the values of many files in one query, keeping
// only the rows whose group is that file's own (the caller supplies the file →
// group map). One query keeps a search listing off the per-row path.
func (r *Repository) FileTagValuesByFileGroup(fileIDs []uint, groupIDByFile map[uint]uint) (map[uint]map[uint][]string, error) {
	if len(fileIDs) == 0 || len(groupIDByFile) == 0 {
		return nil, nil
	}
	groupIDs := make([]uint, 0, len(groupIDByFile))
	seen := make(map[uint]bool, len(groupIDByFile))
	for _, gid := range groupIDByFile {
		if !seen[gid] {
			seen[gid] = true
			groupIDs = append(groupIDs, gid)
		}
	}
	var fts []model.TagGroupTag
	if err := r.db.Where("file_id IN (?) AND group_id IN (?) AND tag_value != ''", fileIDs, groupIDs).Find(&fts).Error; err != nil {
		return nil, err
	}
	m := make(map[uint]map[uint][]string, len(fileIDs))
	for _, ft := range fts {
		if groupIDByFile[ft.FileID] != ft.GroupID {
			continue
		}
		byTag := m[ft.FileID]
		if byTag == nil {
			byTag = make(map[uint][]string)
			m[ft.FileID] = byTag
		}
		byTag[ft.TagID] = append(byTag[ft.TagID], ft.TagValue)
	}
	return m, nil
}

func (r *Repository) RemoveTag(groupID uint, tagID uint, tagValue string) error {
	return r.db.Where("group_id = ? AND tag_id = ? AND tag_value = ?", groupID, tagID, tagValue).Delete(&model.TagGroupTag{}).Error
}

func (r *Repository) UpdateTagValue(ftID uint, newValue string) error {
	return r.db.Model(&model.TagGroupTag{}).Where("id = ?", ftID).Update("tag_value", newValue).Error
}
