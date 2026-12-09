package file

import (
	"encoding/json"
	"fmt"
	"log"
	"path/filepath"
	"regexp"

	repoFile "github.com/XingfenD/tag_file/internal/repository/file"
	repoTagGroup "github.com/XingfenD/tag_file/internal/repository/taggroup"
	configSvc "github.com/XingfenD/tag_file/internal/service/config"
	tagSvc "github.com/XingfenD/tag_file/internal/service/tag"
	"github.com/XingfenD/tag_file/pkg/imgthumb"
)

type Service struct {
	fileRepo     *repoFile.Repository
	tagSvc       *tagSvc.Service
	configSvc    *configSvc.Service
	tagGroupRepo *repoTagGroup.Repository
	thumbCache   *imgthumb.Cache

	// workspaceRoot is the directory stored file_path values are relative to;
	// metaDir holds the scan checkpoint and thumbnail cache. Both are injected
	// so the service never reads the process working directory at call time.
	workspaceRoot string
	metaDir       string
}

func NewService(
	fileRepo *repoFile.Repository,
	tagSvc *tagSvc.Service,
	configSvc *configSvc.Service,
	tagGroupRepo *repoTagGroup.Repository,
	workspaceRoot string,
	metaDir string,
) (*Service, error) {
	// Abs also resolves the empty default through the process working
	// directory; a failure here means no stored path can ever be resolved, so
	// the invariant "workspaceRoot is a non-empty absolute path" holds for
	// every constructed service and no call site re-checks it.
	abs, err := filepath.Abs(workspaceRoot)
	if err != nil {
		return nil, fmt.Errorf("解析工作目录失败: %w", err)
	}
	workspaceRoot = abs
	if metaDir == "" {
		metaDir = filepath.Join(workspaceRoot, ".tagfile")
	}
	return &Service{
		fileRepo:      fileRepo,
		tagSvc:        tagSvc,
		configSvc:     configSvc,
		tagGroupRepo:  tagGroupRepo,
		thumbCache:    imgthumb.NewCache(filepath.Join(metaDir, "thumbs")),
		workspaceRoot: workspaceRoot,
		metaDir:       metaDir,
	}, nil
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

func (s *Service) loadExcludePatterns() []*regexp.Regexp {
	cfg, err := s.configSvc.Find("scan_exclude")
	if err != nil {
		log.Printf("[file] loadExcludePatterns: get config: %v", err)
		return nil
	}
	if cfg == nil {
		return nil
	}
	var patterns []string
	if err := json.Unmarshal([]byte(cfg.ConfigValue), &patterns); err != nil {
		log.Printf("[file] loadExcludePatterns: unmarshal: %v", err)
		return nil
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
	return res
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
	root = dir
	if !filepath.IsAbs(root) {
		root = filepath.Join(base, root)
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return "", "", fmt.Errorf("解析目录路径失败: %w", err)
	}
	if _, inside := relInside(base, root, true); !inside {
		return "", "", fmt.Errorf("目录 %s 不在工作目录 %s 内", dir, base)
	}
	return root, base, nil
}
