package file

import (
	"fmt"
	"log"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/serr"
	"gorm.io/gorm"
)

func (s *Service) ListGroups(filePath string) ([]model.TagGroup, error) {
	file, err := s.fileRepo.Find().ByPath(filePath).Exec()
	if err != nil {
		return nil, fmt.Errorf("查询文件失败: %w", err)
	}
	if file == nil {
		return nil, serr.NotFoundf("文件 '%s' 未注册", filePath)
	}
	return s.tagGroupRepo.FindGroups(file.FileID)
}

// GroupWithCount groups a TagGroup with its tag count (single-query aggregation).
type GroupWithCount struct {
	Group    model.TagGroup
	TagCount int64
}

func (s *Service) ListGroupsWithCounts(filePath string) ([]GroupWithCount, error) {
	file, err := s.fileRepo.Find().ByPath(filePath).Exec()
	if err != nil {
		return nil, fmt.Errorf("查询文件失败: %w", err)
	}
	if file == nil {
		return nil, serr.NotFoundf("文件 '%s' 未注册", filePath)
	}
	rows, err := s.tagGroupRepo.FindGroupsWithCounts(file.FileID)
	if err != nil {
		return nil, fmt.Errorf("查询标签组失败: %w", err)
	}
	result := make([]GroupWithCount, len(rows))
	for i, r := range rows {
		result[i] = GroupWithCount{Group: r.Group, TagCount: r.TagCount}
	}
	return result, nil
}

func (s *Service) CreateGroup(filePath string, groupName string) (*model.TagGroup, error) {
	file, err := s.fileRepo.Find().ByPath(filePath).Exec()
	if err != nil {
		return nil, fmt.Errorf("查询文件失败: %w", err)
	}
	if file == nil {
		return nil, serr.NotFoundf("文件 '%s' 未注册", filePath)
	}

	existing, err := s.tagGroupRepo.FindGroupByName(file.FileID, groupName)
	if err != nil {
		return nil, fmt.Errorf("查询标签组失败: %w", err)
	}
	if existing != nil {
		return nil, serr.Conflictf("标签组 '%s' 已存在", groupName)
	}

	group := &model.TagGroup{
		FileID:    file.FileID,
		GroupName: groupName,
		IsDefault: false,
	}
	if err := s.tagGroupRepo.CreateGroup(group); err != nil {
		return nil, serr.OnCreateRace(func() (bool, error) {
			existing, findErr := s.tagGroupRepo.FindGroupByName(file.FileID, groupName)
			return existing != nil, findErr
		}, serr.Conflictf("标签组 '%s' 已存在", groupName), err,
			func(e error) error { return fmt.Errorf("创建标签组失败: %w", e) })
	}
	return group, nil
}

func (s *Service) DeleteGroup(filePath string, groupID uint) error {
	file, err := s.fileRepo.Find().ByPath(filePath).Exec()
	if err != nil {
		return fmt.Errorf("查询文件失败: %w", err)
	}
	if file == nil {
		return serr.NotFoundf("文件 '%s' 未注册", filePath)
	}

	group, err := s.tagGroupRepo.FindGroupByID(groupID)
	if err != nil {
		return fmt.Errorf("查询标签组失败: %w", err)
	}
	if group == nil {
		return serr.NotFoundf("标签组不存在")
	}
	if group.FileID != file.FileID {
		return serr.Conflictf("标签组不属于该文件")
	}
	return s.deleteGroup(group)
}

// deleteGroup removes an already resolved, owned group; the default group is
// the one no call may delete.
func (s *Service) deleteGroup(group *model.TagGroup) error {
	if group.IsDefault {
		return serr.Conflictf("不能删除默认标签组")
	}
	return s.tagGroupRepo.DeleteGroup(group.GroupID)
}

func (s *Service) ListFileTagsByGroup(filePath string, groupID uint, offset, limit int) ([]model.TagGroupTag, int64, error) {
	file, err := s.fileRepo.Find().ByPath(filePath).Exec()
	if err != nil {
		return nil, 0, fmt.Errorf("查询文件失败: %w", err)
	}
	if file == nil {
		return nil, 0, serr.NotFoundf("文件 '%s' 未注册", filePath)
	}
	return s.tagGroupRepo.GetFileTagsByGroup(file.FileID, groupID, offset, limit)
}

func (s *Service) TagFileToGroup(filePath string, tagID uint, tagValue string, groupID uint) error {
	return s.fileRepo.Transaction(func(tx *gorm.DB) error {
		return s.WithTx(tx).tagFileToGroup(filePath, tagID, tagValue, groupID)
	})
}

// resolveGroupTarget loads the file, its group, and the tag once. A group that
// belongs to another file is a conflict rather than a missing row.
func (s *Service) resolveGroupTarget(filePath string, groupID uint, tagID uint) (*model.File, *model.TagGroup, *model.Tag, error) {
	file, err := s.fileRepo.Find().ByPath(filePath).Exec()
	if err != nil {
		log.Printf("[file] resolveGroupTarget: find file: %v", err)
		return nil, nil, nil, fmt.Errorf("查询文件失败: %w", err)
	}
	if file == nil {
		return nil, nil, nil, serr.NotFoundf("文件 '%s' 未注册，请先 scan", filePath)
	}

	group, err := s.tagGroupRepo.FindGroupByID(groupID)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("查询标签组失败: %w", err)
	}
	if group == nil {
		return nil, nil, nil, serr.NotFoundf("标签组不存在")
	}
	if group.FileID != file.FileID {
		return nil, nil, nil, serr.Conflictf("标签组不属于该文件")
	}

	tag, err := s.tagSvc.FindByID(tagID)
	if err != nil {
		log.Printf("[file] resolveGroupTarget: find tag: %v", err)
		return nil, nil, nil, fmt.Errorf("查询标签失败: %w", err)
	}
	if tag == nil {
		return nil, nil, nil, serr.NotFoundf("标签 %d 不存在", tagID)
	}
	return file, group, tag, nil
}

func (s *Service) tagFileToGroup(filePath string, tagID uint, tagValue string, groupID uint) error {
	file, group, tag, err := s.resolveGroupTarget(filePath, groupID, tagID)
	if err != nil {
		return err
	}
	return s.tagResolved(file, group, tag, tagValue)
}

func (s *Service) tagResolved(file *model.File, group *model.TagGroup, tag *model.Tag, tagValue string) error {
	has, err := s.tagGroupRepo.HasTagValue(group.GroupID, tag.TagID, tagValue)
	if err != nil {
		log.Printf("[file] TagFileToGroup: check tag: %v", err)
		return fmt.Errorf("查询关联失败: %w", err)
	}
	if has {
		if tagValue != "" {
			return serr.Conflictf("标签组中已存在标签 '%s:%s'", tag.TagName, tagValue)
		}
		return serr.Conflictf("标签组中已存在标签 '%s'", tag.TagName)
	}

	if err := s.tagGroupRepo.AddTag(group.GroupID, file.FileID, tag.TagID, tagValue); err != nil {
		return err
	}
	if err := s.fileRepo.IncrementTagCnt(file.FileID, 1); err != nil {
		return fmt.Errorf("更新标签计数失败: %w", err)
	}
	return nil
}

func (s *Service) UntagFileFromGroup(filePath string, tagID uint, tagValue string, groupID uint) error {
	return s.fileRepo.Transaction(func(tx *gorm.DB) error {
		return s.WithTx(tx).untagFileFromGroup(filePath, tagID, tagValue, groupID)
	})
}

func (s *Service) untagFileFromGroup(filePath string, tagID uint, tagValue string, groupID uint) error {
	file, group, tag, err := s.resolveGroupTarget(filePath, groupID, tagID)
	if err != nil {
		return err
	}
	return s.untagResolved(file, group, tag, tagValue)
}

func (s *Service) untagResolved(file *model.File, group *model.TagGroup, tag *model.Tag, tagValue string) error {
	has, err := s.tagGroupRepo.HasTagValue(group.GroupID, tag.TagID, tagValue)
	if err != nil {
		log.Printf("[file] UntagFileFromGroup: check tag: %v", err)
		return fmt.Errorf("查询关联失败: %w", err)
	}
	if has {
		if err := s.tagGroupRepo.RemoveTag(group.GroupID, tag.TagID, tagValue); err != nil {
			return err
		}
		if err := s.fileRepo.IncrementTagCnt(file.FileID, -1); err != nil {
			return fmt.Errorf("更新标签计数失败: %w", err)
		}
		return nil
	}
	return serr.NotFoundf("标签组中不存在标签 '%s'", tag.TagName)
}

func (s *Service) RenameGroup(filePath string, groupID uint, newName string) error {
	file, err := s.fileRepo.Find().ByPath(filePath).Exec()
	if err != nil {
		return fmt.Errorf("查询文件失败: %w", err)
	}
	if file == nil {
		return serr.NotFoundf("文件 '%s' 未注册", filePath)
	}

	group, err := s.tagGroupRepo.FindGroupByID(groupID)
	if err != nil {
		return fmt.Errorf("查询标签组失败: %w", err)
	}
	if group == nil {
		return serr.NotFoundf("标签组不存在")
	}
	if group.FileID != file.FileID {
		return serr.Conflictf("标签组不属于该文件")
	}

	existing, err := s.tagGroupRepo.FindGroupByName(file.FileID, newName)
	if err != nil {
		return fmt.Errorf("查询标签组失败: %w", err)
	}
	if existing != nil && existing.GroupID != groupID {
		return serr.Conflictf("标签组 '%s' 已存在", newName)
	}

	return s.tagGroupRepo.UpdateGroup(group).SetName(newName).Exec()
}

// findNamedGroup resolves both the file and its named group, so callers do not
// look the file up a second time through the ID-based path.
func (s *Service) findNamedGroup(filePath string, groupName string) (*model.File, *model.TagGroup, error) {
	file, err := s.fileRepo.Find().ByPath(filePath).Exec()
	if err != nil {
		return nil, nil, fmt.Errorf("查询文件失败: %w", err)
	}
	if file == nil {
		return nil, nil, serr.NotFoundf("文件 '%s' 未注册", filePath)
	}
	group, err := s.tagGroupRepo.FindGroupByName(file.FileID, groupName)
	if err != nil {
		return nil, nil, fmt.Errorf("查询标签组失败: %w", err)
	}
	if group == nil {
		return nil, nil, serr.NotFoundf("标签组 '%s' 不存在", groupName)
	}
	return file, group, nil
}

// RemoveGroup deletes a named non-default group from an indexed file.
func (s *Service) RemoveGroup(filePath string, groupName string) error {
	_, group, err := s.findNamedGroup(filePath, groupName)
	if err != nil {
		return err
	}
	return s.deleteGroup(group)
}

// TagFileByGroupName adds a tag to a named group of an indexed file.
func (s *Service) TagFileByGroupName(filePath string, groupName string, tagID uint, tagValue string) error {
	return s.fileRepo.Transaction(func(tx *gorm.DB) error {
		svc := s.WithTx(tx)
		file, group, err := svc.findNamedGroup(filePath, groupName)
		if err != nil {
			return err
		}
		tag, err := svc.tagSvc.FindByID(tagID)
		if err != nil {
			return fmt.Errorf("查询标签失败: %w", err)
		}
		if tag == nil {
			return serr.NotFoundf("标签 %d 不存在", tagID)
		}
		return svc.tagResolved(file, group, tag, tagValue)
	})
}

// UntagFileByGroupName removes a tag from a named group of an indexed file.
func (s *Service) UntagFileByGroupName(filePath string, groupName string, tagID uint, tagValue string) error {
	return s.fileRepo.Transaction(func(tx *gorm.DB) error {
		svc := s.WithTx(tx)
		file, group, err := svc.findNamedGroup(filePath, groupName)
		if err != nil {
			return err
		}
		tag, err := svc.tagSvc.FindByID(tagID)
		if err != nil {
			return fmt.Errorf("查询标签失败: %w", err)
		}
		if tag == nil {
			return serr.NotFoundf("标签 %d 不存在", tagID)
		}
		return svc.untagResolved(file, group, tag, tagValue)
	})
}
