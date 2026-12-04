package file

import (
	"fmt"
	"log"
	"strings"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/serr"
)

func (s *Service) FindByPath(path string) (*model.File, error) {
	return s.fileRepo.Find().ByPath(path).Exec()
}

func (s *Service) FindByID(id uint) (*model.File, error) {
	return s.fileRepo.Find().ByID(id).Exec()
}

func (s *Service) FindByIDs(ids []uint) ([]model.File, error) {
	return s.fileRepo.FindByIDs(ids)
}

func (s *Service) ListFilesByDir(dir string) ([]model.File, error) {
	return s.fileRepo.ListByDir(dir)
}

func (s *Service) ListFiles(offset, limit int) ([]model.File, int64, error) {
	list, total, err := s.fileRepo.List().Offset(offset).Limit(limit).Exec()
	if err != nil {
		log.Printf("[file] ListFiles: %v", err)
		return nil, 0, fmt.Errorf("查询文件列表失败: %w", err)
	}
	return list, total, nil
}

func (s *Service) IsIndexed(path string) (bool, error) {
	file, err := s.fileRepo.Find().ByPath(path).Exec()
	if err != nil {
		log.Printf("[file] IsIndexed: %v", err)
		return false, fmt.Errorf("查询文件失败: %w", err)
	}
	return file != nil, nil
}

func (s *Service) GetFileInfo(path string) (*model.File, []model.Tag, map[uint][]string, error) {
	file, err := s.fileRepo.Find().ByPath(path).Exec()
	if err != nil {
		log.Printf("[file] GetFileInfo: find file: %v", err)
		return nil, nil, nil, fmt.Errorf("查询文件失败: %w", err)
	}
	if file == nil {
		return nil, nil, nil, serr.NotFoundf("文件 '%s' 未注册", path)
	}
	group, err := s.tagGroupRepo.FindDefaultGroup(file.FileID)
	if err != nil {
		log.Printf("[file] GetFileInfo: find default group: %v", err)
		return file, nil, nil, nil
	}
	if group == nil {
		return file, nil, nil, nil
	}
	tags, err := s.tagGroupRepo.GetTags(group.GroupID)
	if err != nil {
		log.Printf("[file] GetFileInfo: get tags: %v", err)
		return file, nil, nil, nil
	}
	valMap, err := s.tagGroupRepo.GetFileTagValues(file.FileID, group.GroupID)
	if err != nil {
		valMap = make(map[uint][]string)
	}
	return file, tags, valMap, nil
}

func (s *Service) ListFileTags(path string, offset, limit int) ([]model.TagGroupTag, int64, error) {
	file, err := s.fileRepo.Find().ByPath(path).Exec()
	if err != nil {
		return nil, 0, fmt.Errorf("查询文件失败: %w", err)
	}
	if file == nil {
		return nil, 0, serr.NotFoundf("文件 '%s' 未注册", path)
	}
	return s.tagGroupRepo.GetFileTags(file.FileID, offset, limit)
}

// CountFiles reports the indexed total and the done subset.
func (s *Service) CountFiles() (total, done int64, err error) {
	total, done, err = s.fileRepo.CountFiles()
	if err != nil {
		log.Printf("[file] CountFiles: %v", err)
		return 0, 0, fmt.Errorf("统计文件失败: %w", err)
	}
	return total, done, nil
}

// FindIDsByPaths resolves a batch of workspace paths to file ids in chunks of 500.
func (s *Service) FindIDsByPaths(paths []string) (map[string]uint, error) {
	return s.fileRepo.FindIDsByPaths(paths)
}

// ListPathsUnder returns the indexed files under one directory (direct children
// only when recursive is false).
func (s *Service) ListPathsUnder(dir string, recursive bool) ([]model.File, error) {
	prefix := strings.Trim(dir, "/")
	if prefix == "." {
		prefix = ""
	}
	if prefix != "" {
		prefix += "/"
	}
	return s.fileRepo.FindPathsUnder(prefix, recursive)
}
