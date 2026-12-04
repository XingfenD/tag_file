package file

import (
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/serr"
)

func (s *Service) RenameFile(oldPath string, newName string) (*model.File, error) {
	file, err := s.mustFile(oldPath)
	if err != nil {
		return nil, err
	}

	// newName is joined onto the file's own directory; the shared bare-name
	// rule (also used by upload) rejects separators, backslash names and NUL.
	if err := checkBareName(newName); err != nil {
		return nil, err
	}

	cwd := s.workspaceRoot
	oldAbs := filepath.Join(cwd, oldPath)
	newAbs := filepath.Join(filepath.Dir(oldAbs), newName)

	if _, statErr := os.Stat(oldAbs); statErr != nil {
		return nil, serr.NotFoundf("文件 '%s' 不存在于磁盘", oldPath)
	}
	if _, err := os.Stat(newAbs); err == nil {
		return nil, serr.Conflictf("目标文件名 '%s' 已存在", newName)
	}

	if err := os.Rename(oldAbs, newAbs); err != nil {
		log.Printf("[file] RenameFile: rename: %v", err)
		return nil, fmt.Errorf("重命名文件失败: %w", err)
	}

	newRelPath, _ := filepath.Rel(cwd, newAbs)

	if err := s.fileRepo.Update(file).SetFilePath(newRelPath).SetFileName(newName).Exec(); err != nil {
		log.Printf("[file] RenameFile: update record: %v", err)
		os.Rename(newAbs, oldAbs)
		return nil, fmt.Errorf("更新文件记录失败: %w", err)
	}

	return file, nil
}

func (s *Service) SetFileTagDone(path string, done bool) (*model.File, error) {
	file, err := s.mustFile(path)
	if err != nil {
		return nil, err
	}
	if file.TagDone == done {
		return file, nil
	}
	if err := s.fileRepo.Update(file).SetTagDone(done).Exec(); err != nil {
		log.Printf("[file] SetFileTagDone: update record: %v", err)
		return nil, fmt.Errorf("更新文件记录失败: %w", err)
	}
	return file, nil
}
