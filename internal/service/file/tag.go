package file

import (
	"errors"
	"fmt"
	"log"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/serr"
	"github.com/XingfenD/tag_file/internal/service/validate"
	"gorm.io/gorm"
)

func (s *Service) WithTx(tx *gorm.DB) *Service {
	clone := *s
	clone.fileRepo = s.fileRepo.WithTx(tx)
	clone.tagSvc = s.tagSvc.WithTx(tx)
	clone.tagGroupRepo = s.tagGroupRepo.WithTx(tx)
	return &clone
}

func (s *Service) TagFile(filePath string, tagID uint, tagValue string) error {
	return s.fileRepo.Transaction(func(tx *gorm.DB) error {
		return s.WithTx(tx).tagFile(filePath, tagID, tagValue)
	})
}

func (s *Service) tagFile(filePath string, tagID uint, tagValue string) error {
	file, err := s.mustFile(filePath)
	if err != nil {
		return err
	}

	tag, err := s.tagSvc.FindByID(tagID)
	if errors.Is(err, serr.NotFound) {
		return err
	}
	if err != nil {
		log.Printf("[file] TagFile: find tag: %v", err)
		return fmt.Errorf("查询标签失败: %w", err)
	}

	group, err := s.ensureDefaultGroup(file.FileID)
	if err != nil {
		return err
	}
	return s.tagResolved(file, group, tag, tagValue)
}

// Must run inside the caller's transaction so a failed write cannot leave a groupless file.
func (s *Service) ensureDefaultGroup(fileID uint) (*model.TagGroup, error) {
	group, err := s.tagGroupRepo.FindDefaultGroup(fileID)
	if err != nil {
		return nil, fmt.Errorf("获取默认标签组失败: %w", err)
	}
	if group != nil {
		return group, nil
	}
	group = &model.TagGroup{FileID: fileID, GroupName: "default", IsDefault: true}
	if err := s.tagGroupRepo.CreateGroup(group); err != nil {
		return nil, fmt.Errorf("获取默认标签组失败: %w", err)
	}
	return group, nil
}

func (s *Service) EnsureTagInDefaultGroup(fileID, tagID uint, tagValue string) (bool, error) {
	tagValue, err := validate.Value(tagValue, "标签值", false)
	if err != nil {
		return false, err
	}
	group, err := s.ensureDefaultGroup(fileID)
	if err != nil {
		return false, err
	}
	added, err := s.tagGroupRepo.AddTagIdempotent(group.GroupID, fileID, tagID, tagValue)
	if err != nil {
		log.Printf("[file] EnsureTagInDefaultGroup: insert: %v", err)
		return false, fmt.Errorf("关联标签失败: %w", err)
	}
	if added {
		if err := s.fileRepo.IncrementTagCnt(fileID, 1); err != nil {
			return false, fmt.Errorf("更新标签计数失败: %w", err)
		}
	}
	return added, nil
}

func (s *Service) UntagFile(filePath string, tagID uint, tagValue string) error {
	return s.fileRepo.Transaction(func(tx *gorm.DB) error {
		return s.WithTx(tx).untagFile(filePath, tagID, tagValue)
	})
}

func (s *Service) untagFile(filePath string, tagID uint, tagValue string) error {
	file, err := s.mustFile(filePath)
	if err != nil {
		return err
	}

	tag, err := s.tagSvc.FindByID(tagID)
	if errors.Is(err, serr.NotFound) {
		return err
	}
	if err != nil {
		log.Printf("[file] UntagFile: find tag: %v", err)
		return fmt.Errorf("查询标签失败: %w", err)
	}

	group, err := s.tagGroupRepo.FindDefaultGroup(file.FileID)
	if err != nil {
		return fmt.Errorf("查询默认标签组失败: %w", err)
	}
	if group == nil {
		return serr.NotFoundf("默认标签组不存在")
	}
	return s.untagResolved(file, group, tag, tagValue)
}

func (s *Service) UpdateTagValue(ftID uint, val string) error {
	val, err := validate.Value(val, "标签值", false)
	if err != nil {
		return err
	}
	return s.tagGroupRepo.UpdateTagValue(ftID, val)
}
