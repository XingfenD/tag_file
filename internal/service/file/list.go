package file

import (
	"fmt"
	"log"
	"strings"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/serr"
)

func (s *Service) FindByPath(path string) (*model.File, error) {
	file, err := s.fileRepo.Find().ByPath(path).Exec()
	if err != nil {
		return nil, err
	}
	if file == nil {
		return nil, serr.NotFoundf("文件 '%s' 未注册", path)
	}
	return file, nil
}

func (s *Service) FindByID(id uint) (*model.File, error) {
	file, err := s.fileRepo.Find().ByID(id).Exec()
	if err != nil {
		return nil, err
	}
	if file == nil {
		return nil, serr.NotFoundf("文件 %d 不存在", id)
	}
	return file, nil
}

func (s *Service) FindByIDs(ids []uint) ([]model.File, error) {
	return s.fileRepo.FindByIDs(ids)
}

func (s *Service) ListFilesByDir(dir string) ([]model.File, error) {
	return s.fileRepo.FindFilesUnder(dirPrefix(dir), false)
}

func (s *Service) ListFiles(offset, limit int) ([]model.File, int64, error) {
	list, total, err := s.fileRepo.List().Offset(offset).Limit(limit).Exec()
	if err != nil {
		log.Printf("[file] ListFiles: %v", err)
		return nil, 0, fmt.Errorf("查询文件列表失败: %w", err)
	}
	return list, total, nil
}

func (s *Service) GetFileInfo(path string) (*model.File, []model.Tag, map[uint][]string, error) {
	file, err := s.mustFile(path)
	if err != nil {
		return nil, nil, nil, err
	}
	group, err := s.tagGroupRepo.FindDefaultGroup(file.FileID)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("查询默认标签组失败: %w", err)
	}
	if group == nil {
		return file, nil, nil, nil
	}
	tags, err := s.tagGroupRepo.GetTags(group.GroupID)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("查询标签失败: %w", err)
	}
	valMap, err := s.tagGroupRepo.GetFileTagValues(file.FileID, group.GroupID)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("查询标签值失败: %w", err)
	}
	return file, tags, valMap, nil
}

func (s *Service) ListFileTags(path string, offset, limit int) ([]model.TagGroupTag, int64, error) {
	file, err := s.mustFile(path)
	if err != nil {
		return nil, 0, err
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
	return s.fileRepo.FindPathsUnder(dirPrefix(dir), recursive)
}

// dirPrefix normalises a user-supplied directory to the repo's prefix form:
// "" is the workspace root, otherwise a trailing slash.
func dirPrefix(dir string) string {
	prefix := strings.Trim(dir, "/")
	if prefix == "." {
		prefix = ""
	}
	if prefix != "" {
		prefix += "/"
	}
	return prefix
}
