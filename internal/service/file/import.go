package file

import (
	"fmt"
	"io"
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

// ImportUploaded stages an uploaded file inside the workspace under its base
// name (O_EXCL: an existing name conflicts instead of overwriting) and indexes
// it. Any failure after staging removes the file, so no orphan is left behind.
func (s *Service) ImportUploaded(filename string, r io.Reader) (*model.File, error) {
	name := filepath.Base(filename)
	// 上传名必须只是一个文件名：空串、"."、".."、路径分隔符都会让 Join 落到
	// 工作区目录之外或目录本身；NUL 会穿透到 syscall 变成 500。
	if filename == "" || name == "." || name == ".." || filename != name ||
		strings.ContainsAny(filename, `/\`) || strings.ContainsRune(filename, 0) {
		return nil, serr.Invalidf("文件名不合法: %q", filename)
	}
	if r == nil {
		return nil, serr.Invalidf("上传内容为空")
	}
	// 索引里残留的同名行（磁盘文件已丢）同样算冲突：否则会再插一条同路径记录。
	existing, err := s.fileRepo.Find().ByPath(name).Exec()
	if err != nil {
		return nil, fmt.Errorf("查询文件失败: %w", err)
	}
	if existing != nil {
		return nil, serr.Conflictf("文件 '%s' 已在当前目录", name)
	}

	destPath := filepath.Join(s.workspaceRoot, name)
	dst, err := os.OpenFile(destPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		if os.IsExist(err) {
			return nil, serr.Conflictf("目标文件已存在: %s", name)
		}
		return nil, fmt.Errorf("创建文件失败: %w", err)
	}
	_, copyErr := io.Copy(dst, r)
	closeErr := dst.Close()
	if copyErr != nil {
		os.Remove(destPath)
		return nil, fmt.Errorf("写入文件失败: %w", copyErr)
	}
	if closeErr != nil {
		os.Remove(destPath)
		return nil, fmt.Errorf("关闭文件失败: %w", closeErr)
	}

	relPath, err := filepath.Rel(s.workspaceRoot, destPath)
	if err != nil {
		os.Remove(destPath)
		return nil, fmt.Errorf("解析目标路径失败: %w", err)
	}
	info, err := os.Stat(destPath)
	if err != nil {
		os.Remove(destPath)
		return nil, fmt.Errorf("读取文件信息失败: %w", err)
	}
	file, err := s.createIndexedFile(name, relPath, mediamime.TypeByExtension(destPath), info.Size())
	if err != nil {
		os.Remove(destPath)
		return nil, fmt.Errorf("记录文件失败: %w", err)
	}
	return file, nil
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
		if _, statErr := os.Stat(destPath); statErr == nil {
			// Taken: try the next suffix.
		} else if os.IsNotExist(statErr) {
			break
		} else {
			// Any other stat failure (permissions, a broken mount) would make
			// this loop spin forever on the same path.
			return nil, fmt.Errorf("检查目标文件失败: %w", statErr)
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
	// Close before removing or recording: Windows cannot delete an open file.
	if _, err := dest.ReadFrom(src); err != nil {
		dest.Close()
		os.Remove(destPath)
		return nil, fmt.Errorf("复制文件失败: %w", err)
	}
	if err := dest.Close(); err != nil {
		os.Remove(destPath)
		return nil, fmt.Errorf("写入目标文件失败: %w", err)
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
