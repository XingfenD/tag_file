package file

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/serr"
	"github.com/XingfenD/tag_file/pkg/mediamime"
	"gorm.io/gorm"
)

// createIndexedFile inserts one file row and its default tag group in a single
// transaction: a file without the group every tag write targets is not a state
// the index may hold.
func (s *Service) createIndexedFile(name, relPath, fileType string, size int64) (*model.File, error) {
	var created *model.File
	err := s.fileRepo.Transaction(func(tx *gorm.DB) error {
		file, err := s.fileRepo.WithTx(tx).Create().
			SetName(name).SetPath(relPath).SetSize(size).SetType(fileType).Exec()
		if err != nil {
			return err
		}
		if _, err := s.WithTx(tx).ensureDefaultGroup(file.FileID); err != nil {
			return err
		}
		created = file
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

func (s *Service) ImportFile(extPath string) (*model.File, error) {
	srcPath := extPath
	if !filepath.IsAbs(srcPath) {
		srcPath = filepath.Join(s.workspaceRoot, srcPath)
	}
	absPath, err := filepath.Abs(srcPath)
	if err != nil {
		log.Printf("[file] ImportFile: resolve path: %v", err)
		return nil, serr.Invalidf("解析外部文件路径失败: %v", err)
	}

	info, err := os.Stat(absPath)
	if err != nil {
		log.Printf("[file] ImportFile: stat: %v", err)
		return nil, serr.NotFoundf("无法访问外部文件: %v", err)
	}
	if info.IsDir() {
		return nil, serr.Invalidf("暂不支持导入目录")
	}

	cwd := s.workspaceRoot

	if strings.HasPrefix(absPath, cwd+string(filepath.Separator)) {
		relPath, _ := filepath.Rel(cwd, absPath)
		existing, _ := s.fileRepo.Find().ByPath(relPath).Exec()
		if existing != nil {
			return nil, serr.Conflictf("文件 '%s' 已在当前目录", relPath)
		}
		fileType := mediamime.TypeByExtension(absPath)
		file, err := s.createIndexedFile(info.Name(), relPath, fileType, info.Size())
		if err != nil {
			log.Printf("[file] ImportFile: create record: %v", err)
			return nil, err
		}
		return file, nil
	}

	destName := info.Name()
	destPath := filepath.Join(cwd, destName)
	counter := 1
	for {
		if _, err := os.Stat(destPath); os.IsNotExist(err) {
			break
		}
		ext := filepath.Ext(destName)
		base := strings.TrimSuffix(destName, ext)
		destPath = filepath.Join(cwd, fmt.Sprintf("%s_%d%s", base, counter, ext))
		counter++
	}

	src, err := os.Open(absPath)
	if err != nil {
		log.Printf("[file] ImportFile: open src: %v", err)
		return nil, fmt.Errorf("打开源文件失败: %w", err)
	}
	defer src.Close()

	dest, err := os.Create(destPath)
	if err != nil {
		log.Printf("[file] ImportFile: create dest: %v", err)
		return nil, fmt.Errorf("创建目标文件失败: %w", err)
	}
	defer dest.Close()

	if _, err := dest.ReadFrom(src); err != nil {
		log.Printf("[file] ImportFile: copy: %v", err)
		os.Remove(destPath)
		return nil, fmt.Errorf("复制文件失败: %w", err)
	}

	relPath, _ := filepath.Rel(cwd, destPath)
	fileType := mediamime.TypeByExtension(destPath)

	file, err := s.createIndexedFile(filepath.Base(destPath), relPath, fileType, info.Size())
	if err != nil {
		log.Printf("[file] ImportFile: create record: %v", err)
		os.Remove(destPath)
		return nil, fmt.Errorf("记录文件失败: %w", err)
	}
	return file, nil
}
