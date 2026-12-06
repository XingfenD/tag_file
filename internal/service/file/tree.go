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
)

type TreeNode struct {
	Name     string
	Path     string
	IsDir    bool
	FileID   uint
	FileSize int64
	TagCnt   int
	TagDone  bool
	Children []*TreeNode

	// child indexes Children by name while a tree is being built and is
	// dropped once built; readers only see Children.
	child map[string]*TreeNode
}

type DirContents struct {
	Indexed   []model.File
	Unindexed []UnindexedFile
}

type UnindexedFile struct {
	Name string
	Path string
	Size int64
	Type string
}

func (s *Service) BuildTreeFromDB() ([]*TreeNode, error) {
	files, _, err := s.ListFiles(0, 0)
	if err != nil {
		return nil, err
	}

	root := &TreeNode{Name: ".", IsDir: true, child: map[string]*TreeNode{}}
	for _, f := range files {
		parts := strings.Split(filepath.ToSlash(f.FilePath), "/")
		parent := root
		for i, part := range parts {
			if i == len(parts)-1 {
				parent.Children = append(parent.Children, &TreeNode{
					Name:     part,
					Path:     f.FilePath,
					IsDir:    false,
					FileID:   f.FileID,
					FileSize: f.FileSize,
					TagCnt:   f.TagCnt,
					TagDone:  f.TagDone,
				})
				break
			}
			node := parent.child[part]
			if node == nil {
				node = &TreeNode{
					// filepath.Join(".", part) already yields the root-relative part
					Name:  part,
					Path:  filepath.ToSlash(filepath.Join(parent.Path, part)),
					IsDir: true,
					child: map[string]*TreeNode{},
				}
				parent.child[part] = node
				parent.Children = append(parent.Children, node)
			}
			parent = node
		}
	}
	dropChildIndex(root)

	return root.Children, nil
}

// dropChildIndex frees the build-time name indexes once the tree is complete.
func dropChildIndex(n *TreeNode) {
	n.child = nil
	for _, c := range n.Children {
		dropChildIndex(c)
	}
}

func (s *Service) ExpandDir(dir string) (*DirContents, error) {
	if dir == "" {
		dir = "."
	}

	dirAbs, base, err := s.walkRoot(dir)
	if err != nil {
		return nil, serr.Invalidf("%v", err)
	}
	dirRel, err := filepath.Rel(base, dirAbs)
	if err != nil {
		return nil, serr.Invalidf("解析目录相对路径失败: %v", err)
	}
	dirRel = filepath.ToSlash(dirRel)

	indexed, err := s.ListFilesByDir(dirRel)
	if err != nil {
		log.Printf("[file] ExpandDir: list indexed: %v", err)
		return nil, fmt.Errorf("查询已索引文件失败: %w", err)
	}

	indexedSet := make(map[string]bool, len(indexed))
	for _, f := range indexed {
		indexedSet[f.FilePath] = true
	}

	entries, err := os.ReadDir(dirAbs)
	if err != nil {
		log.Printf("[file] ExpandDir: read dir: %v", err)
		return nil, fmt.Errorf("读取目录失败: %w", err)
	}

	excludePatterns := s.loadExcludePatterns()

	var unindexed []UnindexedFile
	for _, e := range entries {
		if e.IsDir() || matchExclude(excludePatterns, e.Name()) {
			continue
		}
		var p string
		if dirRel == "." {
			p = e.Name()
		} else {
			p = filepath.ToSlash(filepath.Join(dirRel, e.Name()))
		}
		if indexedSet[p] {
			continue
		}
		info, _ := e.Info()
		var size int64
		if info != nil {
			size = info.Size()
		}
		unindexed = append(unindexed, UnindexedFile{
			Name: e.Name(),
			Path: p,
			Size: size,
			Type: mediamime.TypeByExtension(e.Name()),
		})
	}

	return &DirContents{
		Indexed:   indexed,
		Unindexed: unindexed,
	}, nil
}
