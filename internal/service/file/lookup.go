package file

import (
	"fmt"
	"log"
	"path/filepath"
	"strings"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/serr"
)

// mustFile resolves a stored path to its row once for the whole service:
// read failures become a wrapped error, an unknown path answers
// serr.NotFound, so no method re-states the seven-line miss check.
func (s *Service) mustFile(filePath string) (*model.File, error) {
	file, err := s.fileRepo.Find().ByPath(filePath).Exec()
	if err != nil {
		log.Printf("[file] find by path: %v", err)
		return nil, fmt.Errorf("查询文件失败: %w", err)
	}
	if file == nil {
		return nil, serr.NotFoundf("文件 '%s' 未注册", filePath)
	}
	return file, nil
}

// ownedGroup resolves groupID and enforces file ownership: an unknown group
// answers NotFound, another file's group answers Conflict.
func (s *Service) ownedGroup(fileID, groupID uint) (*model.TagGroup, error) {
	group, err := s.tagGroupRepo.FindGroupByID(groupID)
	if err != nil {
		return nil, fmt.Errorf("查询标签组失败: %w", err)
	}
	if group == nil {
		return nil, serr.NotFoundf("标签组不存在")
	}
	if group.FileID != fileID {
		return nil, serr.Conflictf("标签组不属于该文件")
	}
	return group, nil
}

// checkBareName is the single standard for "one filename, nothing else":
// empty, ".", "..", separators (both kinds, even where the OS treats \ as a
// legal char), NUL, or any path with directories attached.
func checkBareName(name string) error {
	if name == "" || filepath.Base(name) != name || name == "." || name == ".." ||
		strings.ContainsAny(name, `/\`) || strings.ContainsRune(name, 0) {
		return serr.Invalidf("文件名不合法: %q", name)
	}
	return nil
}

// relInside returns rel when abs lies under base. allowSelf=true admits base
// itself (rel "."), which the scan-root check needs; file paths that get
// joined onto the workspace must use allowSelf=false.
func relInside(base, abs string, allowSelf bool) (string, bool) {
	rel, err := filepath.Rel(base, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	if rel == "." && !allowSelf {
		return "", false
	}
	return rel, true
}
