package api

import (
	fileSvc "github.com/XingfenD/tag_file/internal/service/file"
	"github.com/gin-gonic/gin"
)

// FileTreeNode represents a node in the filesystem tree.
// AIStatus is only ever set on file leaves; a directory has no status of its
// own.
type FileTreeNode struct {
	ID        uint            `json:"id,omitempty"`
	Name      string          `json:"name"`
	Path      string          `json:"path"`
	IsDir     bool            `json:"is_dir"`
	Indexed   bool            `json:"indexed"`
	TagCnt    int             `json:"tag_cnt"`
	TagDone   bool            `json:"tag_done"`
	AIStatus  string          `json:"ai_status,omitempty"`
	FileSize  int64           `json:"file_size,omitempty"`
	FileCount int             `json:"file_count,omitempty"`
	DoneCount int             `json:"done_count,omitempty"`
	Children  []*FileTreeNode `json:"children,omitempty"`
}

// DirEntry represents a file entry in a directory listing.
type DirEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Size int64  `json:"size"`
	Type string `json:"type"`
}

// computeDirStats fills TagCnt (subtree tag count), FileCount (every file in
// the subtree) and DoneCount (files marked tagging-done) for every directory
// in one post-order pass. A file leaf contributes its own count.
func computeDirStats(node *FileTreeNode) (files, done int) {
	if !node.IsDir {
		if node.TagDone {
			return 1, 1
		}
		return 1, 0
	}
	tagCnt := 0
	for _, c := range node.Children {
		f, d := computeDirStats(c)
		files += f
		done += d
		tagCnt += c.TagCnt
	}
	node.TagCnt = tagCnt
	node.FileCount = files
	node.DoneCount = done
	return files, done
}

// HandleFileTree responds to GET /api/files.
// Builds the file tree from the database (no filesystem scan).
func (rt *Router) HandleFileTree(c *gin.Context) {
	treeNodes, err := rt.FileSvc.BuildTreeFromDB()
	if err != nil {
		respondServiceErr(c, err)
		return
	}

	ids := make([]uint, 0, len(treeNodes))
	var collect func(nodes []*fileSvc.TreeNode)
	collect = func(nodes []*fileSvc.TreeNode) {
		for _, n := range nodes {
			if n.IsDir {
				collect(n.Children)
			} else {
				ids = append(ids, n.FileID)
			}
		}
	}
	collect(treeNodes)

	aiStatus, err := rt.AISvc.FileStatuses(ids)
	if err != nil {
		respondServiceErr(c, err)
		return
	}

	tree := convertTreeNodes(treeNodes, aiStatus)
	if tree == nil {
		// 空工作区回 []：页面用数组判空态，null 会被当成加载失败。
		tree = []*FileTreeNode{}
	}
	for _, n := range tree {
		computeDirStats(n)
	}

	respondOK(c, "ok", map[string]any{"tree": tree})
}

func convertTreeNodes(nodes []*fileSvc.TreeNode, aiStatus map[uint]string) []*FileTreeNode {
	if nodes == nil {
		return nil
	}
	result := make([]*FileTreeNode, len(nodes))
	for i, n := range nodes {
		result[i] = &FileTreeNode{
			ID:       n.FileID,
			Name:     n.Name,
			Path:     n.Path,
			IsDir:    n.IsDir,
			Indexed:  !n.IsDir,
			TagCnt:   n.TagCnt,
			TagDone:  n.TagDone,
			AIStatus: aiStatus[n.FileID],
			FileSize: n.FileSize,
			Children: convertTreeNodes(n.Children, aiStatus),
		}
	}
	return result
}

// HandleListDirs responds to GET /api/files/dirs.
// Returns the workspace-relative directory candidates for the review page's
// directory typeahead, already pruned by scan_exclude so a configured-away
// subtree is never suggested.
func (rt *Router) HandleListDirs(c *gin.Context) {
	dirs, err := rt.FileSvc.SuggestDirs(0)
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "ok", map[string]any{"dirs": dirs})
}

// HandleExpandDir responds to GET /api/files/expand?dir=xxx.
// Returns indexed and unindexed files in a directory (single-level read).
func (rt *Router) HandleExpandDir(c *gin.Context) {
	dir := c.Query("dir")
	if dir == "" {
		dir = "."
	}

	contents, err := rt.FileSvc.ExpandDir(dir)
	if err != nil {
		respondServiceErr(c, err)
		return
	}

	// One batched read for the whole listing; FileStatuses costs nothing when
	// the directory holds no indexed file.
	ids := make([]uint, 0, len(contents.Indexed))
	for _, f := range contents.Indexed {
		ids = append(ids, f.FileID)
	}
	aiStatus, err := rt.AISvc.FileStatuses(ids)
	if err != nil {
		respondServiceErr(c, err)
		return
	}

	indexed := make([]FileItem, 0, len(contents.Indexed))
	for _, f := range contents.Indexed {
		indexed = append(indexed, FileItem{
			ID:       f.FileID,
			Path:     f.FilePath,
			Name:     f.FileName,
			Size:     f.FileSize,
			Type:     f.FileType,
			TagCnt:   f.TagCnt,
			TagDone:  f.TagDone,
			AIStatus: aiStatus[f.FileID],
		})
	}

	unindexed := make([]DirEntry, 0, len(contents.Unindexed))
	for _, u := range contents.Unindexed {
		unindexed = append(unindexed, DirEntry{
			Name: u.Name,
			Path: u.Path,
			Size: u.Size,
			Type: u.Type,
		})
	}

	respondOK(c, "ok", map[string]any{
		"indexed":   indexed,
		"unindexed": unindexed,
	})
}
