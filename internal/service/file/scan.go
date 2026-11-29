package file

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/pkg/mediamime"

	"gorm.io/gorm"
)

type fileEntry struct {
	Path    string `json:"path"`
	Indexed bool   `json:"indexed"`
}

type scanState struct {
	Time       int64    `json:"time"`
	Root       string   `json:"root"`
	FilesFound int      `json:"files_found"`
	FilesAdded int      `json:"files_added"`
	Errors     []string `json:"errors,omitempty"`
}

type diffState struct {
	Time       int64       `json:"time"`
	Root       string      `json:"root"`
	FilesFound int         `json:"files_found"`
	Unindexed  int         `json:"unindexed"`
	Files      []fileEntry `json:"files"`
	Errors     []string    `json:"errors,omitempty"`
}

type ScanResult struct {
	Root        string
	FilesFound  int
	FilesAdded  int
	DirsScanned int
	Errors      []string
}

type DiffResult struct {
	Root           string
	FilesFound     int
	FilesUnindexed int
	Unindexed      []string
	AllFiles       []DiffFileEntry
	Errors         []string
}

type DiffFileEntry struct {
	Path    string
	Indexed bool
}

func (s *Service) buildFileModel(fullPath string, base string, info fs.FileInfo) (*model.File, string, error) {
	relPath, err := filepath.Rel(base, fullPath)
	if err != nil {
		return nil, "", err
	}
	fileType := mediamime.TypeByExtension(fullPath)
	return &model.File{
		FilePath: relPath,
		FileName: info.Name(),
		FileSize: info.Size(),
		FileType: fileType,
	}, relPath, nil
}

func (s *Service) loadScanState() scanState {
	data, err := os.ReadFile(filepath.Join(s.metaDir, "scan_state"))
	if err != nil {
		return scanState{}
	}
	var state scanState
	if err := json.Unmarshal(data, &state); err != nil {
		return scanState{}
	}
	return state
}

func (s *Service) saveScanState(result *ScanResult) {
	os.MkdirAll(s.metaDir, 0755)
	state := scanState{
		Time:       time.Now().Unix(),
		Root:       result.Root,
		FilesFound: result.FilesFound,
		FilesAdded: result.FilesAdded,
		Errors:     result.Errors,
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		log.Printf("[file] saveScanState: marshal: %v", err)
		return
	}
	if err := os.WriteFile(filepath.Join(s.metaDir, "scan_state"), data, 0644); err != nil {
		log.Printf("[file] saveScanState: write: %v", err)
	}
}

func (s *Service) ScanDirectory(dir string) (*ScanResult, error) {
	return s.ScanDirectoryOptions(dir, false)
}

func (s *Service) ScanDirectoryOptions(dir string, full bool) (*ScanResult, error) {
	root, base, err := s.walkRoot(dir)
	if err != nil {
		log.Printf("[file] ScanDirectoryOptions: %v", err)
		return nil, err
	}

	indexed, err := s.fileRepo.GetIndexedPaths()
	if err != nil {
		log.Printf("[file] ScanDirectoryOptions: load indexed: %v", err)
		return nil, fmt.Errorf("加载索引失败: %w", err)
	}

	lastScan := s.loadScanState()
	if full {
		lastScan.Time = 0
	} else if rootInfo, statErr := os.Stat(root); statErr == nil {
		if rootInfo.ModTime().Unix() > lastScan.Time {
			lastScan.Time = 0
		}
	}

	result := &ScanResult{Root: root}
	var newFiles []model.File

	excludePatterns, _ := s.loadExcludePatterns()

	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if matchExclude(excludePatterns, d.Name()) {
				return filepath.SkipDir
			}
			result.DirsScanned++
			return nil
		}
		if matchExclude(excludePatterns, d.Name()) {
			return nil
		}
		result.FilesFound++

		if !full {
			fi, fiErr := d.Info()
			if fiErr == nil && fi.ModTime().Unix() <= lastScan.Time {
				return nil
			}
		}

		info, infoErr := d.Info()
		if infoErr != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("%s: %v", path, infoErr))
			return nil
		}

		file, relPath, buildErr := s.buildFileModel(path, base, info)
		if buildErr != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("%s: %v", path, buildErr))
			return nil
		}
		if indexed[relPath] {
			return nil
		}
		newFiles = append(newFiles, *file)
		indexed[relPath] = true
		return nil
	})
	if err != nil {
		return nil, err
	}

	if len(newFiles) > 0 {
		if err := s.fileRepo.Transaction(func(tx *gorm.DB) error {
			if err := s.fileRepo.WithTx(tx).CreateBatch(newFiles); err != nil {
				return fmt.Errorf("批量写入失败: %w", err)
			}
			groups := make([]model.TagGroup, len(newFiles))
			for i := range newFiles {
				groups[i] = model.TagGroup{
					FileID:    newFiles[i].FileID,
					GroupName: "default",
					IsDefault: true,
				}
			}
			if err := s.tagGroupRepo.WithTx(tx).CreateGroupsBatch(groups); err != nil {
				return fmt.Errorf("创建默认标签组失败: %w", err)
			}
			return nil
		}); err != nil {
			log.Printf("[file] ScanDirectoryOptions: %v", err)
			return nil, err
		}
		result.FilesAdded = len(newFiles)
	}

	s.saveScanState(result)
	return result, nil
}
