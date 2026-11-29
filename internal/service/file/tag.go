package file

import (
	"fmt"
	"log"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/serr"
	"gorm.io/gorm"
)

// WithTx returns the same service bound to tx, so a caller that already owns a
// transaction (the review gate) reuses this service's invariants inside it.
func (s *Service) WithTx(tx *gorm.DB) *Service {
	clone := *s
	clone.fileRepo = s.fileRepo.WithTx(tx)
	clone.tagRepo = s.tagRepo.WithTx(tx)
	clone.tagGroupRepo = s.tagGroupRepo.WithTx(tx)
	return &clone
}

func (s *Service) TagFile(filePath string, tagID uint, tagValue string) error {
	return s.fileRepo.Transaction(func(tx *gorm.DB) error {
		return s.WithTx(tx).tagFile(filePath, tagID, tagValue)
	})
}

func (s *Service) tagFile(filePath string, tagID uint, tagValue string) error {
	file, err := s.fileRepo.Find().ByPath(filePath).Exec()
	if err != nil {
		log.Printf("[file] TagFile: find file: %v", err)
		return fmt.Errorf("查询文件失败: %w", err)
	}
	if file == nil {
		return serr.NotFoundf("文件 '%s' 未注册，请先 scan", filePath)
	}

	tag, err := s.tagRepo.Find().ByID(tagID).Exec()
	if err != nil {
		log.Printf("[file] TagFile: find tag: %v", err)
		return fmt.Errorf("查询标签失败: %w", err)
	}
	if tag == nil {
		return serr.NotFoundf("标签 %d 不存在", tagID)
	}

	group, err := s.ensureDefaultGroup(file.FileID)
	if err != nil {
		return err
	}

	has, err := s.tagGroupRepo.HasTagValue(group.GroupID, tag.TagID, tagValue)
	if err != nil {
		log.Printf("[file] TagFile: check tag: %v", err)
		return fmt.Errorf("查询关联失败: %w", err)
	}
	if has {
		if tagValue != "" {
			return serr.Conflictf("文件已存在标签 '%s:%s'", tag.TagName, tagValue)
		}
		return serr.Conflictf("文件已存在标签 '%s'", tag.TagName)
	}

	if err := s.tagGroupRepo.AddTag(group.GroupID, file.FileID, tag.TagID, tagValue); err != nil {
		return err
	}
	if err := s.fileRepo.IncrementTagCnt(file.FileID, 1); err != nil {
		return fmt.Errorf("更新标签计数失败: %w", err)
	}
	return nil
}

// ensureDefaultGroup returns the file's default group, creating it when the
// row predates the group table. It runs inside the caller's transaction so a
// failure cannot leave a file without the group every tag write targets.
func (s *Service) ensureDefaultGroup(fileID uint) (*model.TagGroup, error) {
	group, err := s.tagGroupRepo.FindDefaultGroup(fileID)
	if err == nil {
		return group, nil
	}
	if createErr := s.tagGroupRepo.CreateGroup(&model.TagGroup{
		FileID:    fileID,
		GroupName: "default",
		IsDefault: true,
	}); createErr != nil {
		return nil, fmt.Errorf("获取默认标签组失败: %w", createErr)
	}
	group, err = s.tagGroupRepo.FindDefaultGroup(fileID)
	if err != nil {
		return nil, fmt.Errorf("获取默认标签组失败: %w", err)
	}
	return group, nil
}

func (s *Service) UntagFile(filePath string, tagID uint, tagValue string) error {
	return s.fileRepo.Transaction(func(tx *gorm.DB) error {
		return s.WithTx(tx).untagFile(filePath, tagID, tagValue)
	})
}

func (s *Service) untagFile(filePath string, tagID uint, tagValue string) error {
	file, err := s.fileRepo.Find().ByPath(filePath).Exec()
	if err != nil {
		log.Printf("[file] UntagFile: find file: %v", err)
		return fmt.Errorf("查询文件失败: %w", err)
	}
	if file == nil {
		return serr.NotFoundf("文件 '%s' 未注册", filePath)
	}

	tag, err := s.tagRepo.Find().ByID(tagID).Exec()
	if err != nil {
		log.Printf("[file] UntagFile: find tag: %v", err)
		return fmt.Errorf("查询标签失败: %w", err)
	}
	if tag == nil {
		return serr.NotFoundf("标签 %d 不存在", tagID)
	}

	group, err := s.tagGroupRepo.FindDefaultGroup(file.FileID)
	if err != nil {
		return serr.NotFoundf("默认标签组不存在")
	}

	has, err := s.tagGroupRepo.HasTagValue(group.GroupID, tag.TagID, tagValue)
	if err != nil {
		log.Printf("[file] UntagFile: check tag: %v", err)
		return fmt.Errorf("查询关联失败: %w", err)
	}
	if !has {
		return serr.NotFoundf("文件不存在标签 '%s'", tag.TagName)
	}

	if err := s.tagGroupRepo.RemoveTag(group.GroupID, tag.TagID, tagValue); err != nil {
		return err
	}
	if err := s.fileRepo.IncrementTagCnt(file.FileID, -1); err != nil {
		return fmt.Errorf("更新标签计数失败: %w", err)
	}
	return nil
}

// createDefaultGroup is the best-effort form used by callers that are not
// already inside a transaction.
func (s *Service) createDefaultGroup(fileID uint) {
	if err := s.tagGroupRepo.CreateGroup(&model.TagGroup{
		FileID:    fileID,
		GroupName: "default",
		IsDefault: true,
	}); err != nil {
		log.Printf("[file] createDefaultGroup: %v", err)
	}
}

func (s *Service) UpdateTagValue(ftID uint, val string) error {
	return s.tagGroupRepo.UpdateTagValue(ftID, val)
}
