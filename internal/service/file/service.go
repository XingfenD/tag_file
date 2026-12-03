package file

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	repoConfig "github.com/XingfenD/tag_file/internal/repository/config"
	repoFile "github.com/XingfenD/tag_file/internal/repository/file"
	repoTag "github.com/XingfenD/tag_file/internal/repository/tag"
	repoTagGroup "github.com/XingfenD/tag_file/internal/repository/taggroup"
)

type Service struct {
	fileRepo     *repoFile.Repository
	tagRepo      *repoTag.Repository
	configRepo   *repoConfig.Repository
	tagGroupRepo *repoTagGroup.Repository

	// workspaceRoot is the directory stored file_path values are relative to;
	// metaDir holds scan/diff state. Both are injected so the service never
	// reads the process working directory at call time.
	workspaceRoot string
	metaDir       string
}

func NewService(
	fileRepo *repoFile.Repository,
	tagRepo *repoTag.Repository,
	configRepo *repoConfig.Repository,
	tagGroupRepo *repoTagGroup.Repository,
	workspaceRoot string,
	metaDir string,
) *Service {
	if workspaceRoot == "" {
		workspaceRoot, _ = os.Getwd()
	}
	abs, err := filepath.Abs(workspaceRoot)
	if err == nil {
		workspaceRoot = abs
	}
	if metaDir == "" {
		metaDir = filepath.Join(workspaceRoot, ".tagfile")
	}
	return &Service{
		fileRepo:      fileRepo,
		tagRepo:       tagRepo,
		configRepo:    configRepo,
		tagGroupRepo:  tagGroupRepo,
		workspaceRoot: workspaceRoot,
		metaDir:       metaDir,
	}
}

// WorkspaceRoot is the directory stored paths are relative to.
func (s *Service) WorkspaceRoot() string { return s.workspaceRoot }

// ResolveAbsPath turns a stored path into the path on disk, joining it to the
// workspace root unless it is already absolute.
func (s *Service) ResolveAbsPath(storedPath string) string {
	if filepath.IsAbs(storedPath) {
		return storedPath
	}
	return filepath.Join(s.workspaceRoot, storedPath)
}

func (s *Service) loadExcludePatterns() ([]*regexp.Regexp, error) {
	cfg, err := s.configRepo.Get("scan_exclude")
	if err != nil {
		log.Printf("[file] loadExcludePatterns: get config: %v", err)
		return nil, nil
	}
	if cfg == nil {
		return nil, nil
	}
	var patterns []string
	if err := json.Unmarshal([]byte(cfg.ConfigValue), &patterns); err != nil {
		log.Printf("[file] loadExcludePatterns: unmarshal: %v", err)
		return nil, nil
	}
	var res []*regexp.Regexp
	for _, p := range patterns {
		r, err := regexp.Compile(p)
		if err != nil {
			log.Printf("[file] loadExcludePatterns: invalid regex %q: %v", p, err)
			continue
		}
		res = append(res, r)
	}
	return res, nil
}

func matchExclude(patterns []*regexp.Regexp, name string) bool {
	for _, r := range patterns {
		if r.MatchString(name) {
			return true
		}
	}
	return false
}

// walkRoot resolves a scan/diff argument into the directory to walk plus the
// workspace root that indexed paths are relative to. Stored paths only mean
// anything against the workspace root — the tree, detail and raw endpoints all
// resolve them there — so a walk may not start outside it.
func (s *Service) walkRoot(dir string) (root, base string, err error) {
	if dir == "" {
		dir = "."
	}
	base = s.workspaceRoot
	if base == "" {
		return "", "", fmt.Errorf("解析工作目录失败: 未配置工作目录")
	}
	root = dir
	if !filepath.IsAbs(root) {
		root = filepath.Join(base, root)
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return "", "", fmt.Errorf("解析目录路径失败: %w", err)
	}
	rel, err := filepath.Rel(base, root)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", "", fmt.Errorf("目录 %s 不在工作目录 %s 内", dir, base)
	}
	return root, base, nil
}
