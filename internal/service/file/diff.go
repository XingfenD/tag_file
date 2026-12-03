package file

import (
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
)

func (s *Service) DiffUnindexed(dir string, recursive bool) (*DiffResult, error) {
	root, base, err := s.walkRoot(dir)
	if err != nil {
		log.Printf("[file] DiffUnindexed: %v", err)
		return nil, err
	}

	indexed, err := s.fileRepo.GetIndexedPaths()
	if err != nil {
		log.Printf("[file] DiffUnindexed: load indexed: %v", err)
		return nil, fmt.Errorf("加载索引失败: %w", err)
	}

	result := &DiffResult{Root: root}

	excludePatterns, _ := s.loadExcludePatterns()

	walkFn := func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if recursive {
				if matchExclude(excludePatterns, d.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			return nil
		}
		if matchExclude(excludePatterns, d.Name()) {
			return nil
		}
		result.FilesFound++
		relPath, relErr := filepath.Rel(base, path)
		if relErr != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("%s: %v", path, relErr))
			return nil
		}
		isIndexed := indexed[relPath]
		result.AllFiles = append(result.AllFiles, DiffFileEntry{Path: relPath, Indexed: isIndexed})
		if !isIndexed {
			result.Unindexed = append(result.Unindexed, relPath)
			result.FilesUnindexed++
		}
		return nil
	}

	if recursive {
		filepath.WalkDir(root, walkFn)
	} else {
		entries, err := os.ReadDir(root)
		if err != nil {
			log.Printf("[file] DiffUnindexed: read dir: %v", err)
			return nil, fmt.Errorf("读取目录失败: %w", err)
		}
		for _, e := range entries {
			walkFn(filepath.Join(root, e.Name()), e, nil)
		}
	}

	return result, nil
}
