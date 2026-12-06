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
}

// HandleFileTree builds the tree from the database, never the filesystem.
func (rt *Router) HandleFileTree(c *gin.Context) {
	treeNodes, err := rt.FileSvc.BuildTreeFromDB()
	if err != nil {
		respondServiceErr(c, err)
		return
	}

	// One recursion converts service rows to wire nodes, collects the file
	// leaves (for the batch status read) and folds the subtree counts back up.
	var leaves []*FileTreeNode
	tree := convertTreeNodes(treeNodes, &leaves)
	if tree == nil {
		// 空工作区回 []：页面用数组判空态，null 会被当成加载失败。
		tree = []*FileTreeNode{}
	}

	ids := make([]uint, 0, len(leaves))
	for _, leaf := range leaves {
		ids = append(ids, leaf.ID)
	}
	aiStatus, err := rt.AISvc.FileStatuses(ids)
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	for _, leaf := range leaves {
		leaf.AIStatus = aiStatus[leaf.ID]
	}

	respondOK(c, "ok", map[string]any{"tree": tree})
}

// convertTreeNodes converts one service tree level, appending every file leaf
// it builds to leaves; directory nodes get their subtree rollup
// (tag counts, file and done totals) folded from children in the same pass.
func convertTreeNodes(nodes []*fileSvc.TreeNode, leaves *[]*FileTreeNode) []*FileTreeNode {
	if nodes == nil {
		return nil
	}
	result := make([]*FileTreeNode, len(nodes))
	for i, n := range nodes {
		node := &FileTreeNode{
			ID:       n.FileID,
			Name:     n.Name,
			Path:     n.Path,
			IsDir:    n.IsDir,
			Indexed:  !n.IsDir,
			TagCnt:   n.TagCnt,
			TagDone:  n.TagDone,
			FileSize: n.FileSize,
		}
		if n.IsDir {
			files, done, tagCnt := 0, 0, 0
			node.Children = convertTreeNodes(n.Children, leaves)
			for _, child := range node.Children {
				// Leaves carry their own tag count but no rollup fields; the
				// wire contract keeps file_count/done_count dir-only.
				if child.IsDir {
					files += child.FileCount
					done += child.DoneCount
				} else {
					files++
					if child.TagDone {
						done++
					}
				}
				tagCnt += child.TagCnt
			}
			if len(node.Children) == 0 {
				node.Children = nil
			}
			node.TagCnt = tagCnt
			node.FileCount = files
			node.DoneCount = done
		} else {
			*leaves = append(*leaves, node)
		}
		result[i] = node
	}
	return result
}

// HandleListDirs 返回审核页目录联想候选（工作区相对路径），已按 scan_exclude 剪枝——被排除的子树不得出现在建议里。
func (rt *Router) HandleListDirs(c *gin.Context) {
	dirs, err := rt.FileSvc.SuggestDirs(0)
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "ok", map[string]any{"dirs": dirs})
}

// HandleExpandDir 返回 ?dir= 下一层未入库文件（单层读取）；已入库行由整树列表负责渲染。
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

	unindexed := make([]DirEntry, 0, len(contents.Unindexed))
	for _, u := range contents.Unindexed {
		unindexed = append(unindexed, DirEntry{
			Name: u.Name,
			Path: u.Path,
			Size: u.Size,
		})
	}

	respondOK(c, "ok", map[string]any{
		"unindexed": unindexed,
	})
}
