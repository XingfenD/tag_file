package taggroup

import (
	"github.com/XingfenD/tag_file/internal/model"
)

func (r *Repository) AddTag(groupID uint, fileID uint, tagID uint, tagValue string) error {
	t := model.TagGroupTag{GroupID: groupID, FileID: fileID, TagID: tagID, TagValue: tagValue}
	return r.db.Create(&t).Error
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
	var total int64
	if err := r.db.Model(&model.TagGroupTag{}).Where("file_id = ?", fileID).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var fts []model.TagGroupTag
	q := r.db.Preload("Tag.Category").Preload("Group").Where("file_id = ?", fileID).Order("id")
	if limit > 0 {
		q = q.Offset(offset).Limit(limit)
	}
	err := q.Find(&fts).Error
	return fts, total, err
}

func (r *Repository) GetFileTagsByGroup(fileID uint, groupID uint, offset, limit int) ([]model.TagGroupTag, int64, error) {
	var total int64
	if err := r.db.Model(&model.TagGroupTag{}).Where("file_id = ? AND group_id = ?", fileID, groupID).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var fts []model.TagGroupTag
	q := r.db.Preload("Tag.Category").Preload("Group").Where("file_id = ? AND group_id = ?", fileID, groupID).Order("id")
	if limit > 0 {
		q = q.Offset(offset).Limit(limit)
	}
	err := q.Find(&fts).Error
	return fts, total, err
}

func (r *Repository) GetAllFileTagValues(fileID uint) (map[uint][]string, error) {
	var fts []model.TagGroupTag
	err := r.db.Where("file_id = ? AND tag_value != ''", fileID).Find(&fts).Error
	if err != nil {
		return nil, err
	}
	m := make(map[uint][]string)
	for _, ft := range fts {
		m[ft.TagID] = append(m[ft.TagID], ft.TagValue)
	}
	return m, nil
}

// FileTagValuesBatch loads the per-tag values of many files in one query, so a
// search listing does not issue one query per row.
func (r *Repository) FileTagValuesBatch(fileIDs []uint) (map[uint]map[uint][]string, error) {
	if len(fileIDs) == 0 {
		return nil, nil
	}
	var fts []model.TagGroupTag
	if err := r.db.Where("file_id IN (?) AND tag_value != ''", fileIDs).Find(&fts).Error; err != nil {
		return nil, err
	}
	m := make(map[uint]map[uint][]string, len(fileIDs))
	for _, ft := range fts {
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
