package api

import (
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
)

// findTreeNode walks the JSON tree returned by GET /api/files.
func findTreeNode(t *testing.T, nodes []any, path string) map[string]any {
	t.Helper()
	for _, raw := range nodes {
		n, _ := raw.(map[string]any)
		if n == nil {
			continue
		}
		if n["path"] == path {
			return n
		}
		if children, ok := n["children"].([]any); ok {
			if found := findTreeNode(t, children, path); found != nil {
				return found
			}
		}
	}
	return nil
}

func wantInt(t *testing.T, node map[string]any, key string, want int) {
	t.Helper()
	got, ok := node[key]
	if !ok {
		t.Errorf("%v: missing %s, want %d", node["path"], key, want)
		return
	}
	if got != float64(want) {
		t.Errorf("%v: %s = %v, want %d", node["path"], key, got, want)
	}
}

// The directory aggregates are computed in one post-order pass
// (computeDirStats): a directory's tag count is the sum of its subtree, its
// file count every file underneath, and its done count only the finished ones.
func TestFileTreeAggregatesSubtreeTotals(t *testing.T) {
	r := newTestEngine(t)
	seed := []model.File{
		{FilePath: "dir1/dir2/a.mp4", FileName: "a.mp4", FileSize: 1, FileType: "video/mp4", TagCnt: 3, TagDone: true},
		{FilePath: "dir1/b.mp4", FileName: "b.mp4", FileSize: 1, FileType: "video/mp4", TagCnt: 2},
		{FilePath: "root.mp4", FileName: "root.mp4", FileSize: 1, FileType: "video/mp4", TagCnt: 1, TagDone: true},
	}
	for i := range seed {
		mustCreate(t, testDB, &seed[i])
	}

	code, out := doRequest(t, r, "GET", "/api/files", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	tree, _ := out["tree"].([]any)
	if len(tree) != 2 {
		t.Fatalf("root children = %d, want dir1 and root.mp4", len(tree))
	}

	dir1 := findTreeNode(t, tree, "dir1")
	if dir1 == nil {
		t.Fatal("dir1 not found in tree")
	}
	wantInt(t, dir1, "tag_cnt", 5)
	wantInt(t, dir1, "file_count", 2)
	wantInt(t, dir1, "done_count", 1)

	dir2 := findTreeNode(t, tree, "dir1/dir2")
	if dir2 == nil {
		t.Fatal("dir1/dir2 not found in tree")
	}
	wantInt(t, dir2, "tag_cnt", 3)
	wantInt(t, dir2, "file_count", 1)
	wantInt(t, dir2, "done_count", 1)

	root := findTreeNode(t, tree, "root.mp4")
	if root == nil {
		t.Fatal("root.mp4 not found in tree")
	}
	wantInt(t, root, "tag_cnt", 1)
	if _, ok := root["file_count"]; ok {
		t.Errorf("file leaf must not carry file_count, got %v", root["file_count"])
	}
	if _, ok := root["done_count"]; ok {
		t.Errorf("file leaf must not carry done_count, got %v", root["done_count"])
	}
}

// An empty workspace answers tree: [] rather than null: the file page renders
// its empty state from the array, and a null tree reads as a load failure.
func TestFileTreeEmptyWorkspaceReturnsEmptyArray(t *testing.T) {
	r := newTestEngine(t)

	code, out := doRequest(t, r, "GET", "/api/files", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	tree, ok := out["tree"].([]any)
	if !ok {
		t.Fatalf("tree = %#v, want an empty array", out["tree"])
	}
	if len(tree) != 0 {
		t.Fatalf("tree = %v, want empty", tree)
	}
}

// The file tree carries each indexed file's id: the thumbnails in the tree
// request /api/files/raw/<id>, and a name alone cannot address a duplicate.
func TestFileTreeLeafCarriesFileID(t *testing.T) {
	r := newTestEngine(t)
	f := model.File{FilePath: "pics/a.jpg", FileName: "a.jpg", FileSize: 1, FileType: "image/jpeg"}
	mustCreate(t, testDB, &f)

	code, out := doRequest(t, r, "GET", "/api/files", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	tree, _ := out["tree"].([]any)
	leaf := findTreeNode(t, tree, "pics/a.jpg")
	if leaf == nil {
		t.Fatal("pics/a.jpg not found in tree")
	}
	if got, _ := leaf["id"].(float64); uint(got) != f.FileID {
		t.Errorf("leaf id = %v, want %d", leaf["id"], f.FileID)
	}
}

func TestExpandDirEmptyReturnsEmptyArrays(t *testing.T) {
	// 空工作区必须是显式的临时目录：workspaceRoot 为空串时 "." 会解析到
	// 进程工作目录（本包源码目录），列出一堆 .go 文件。
	r, _ := newWorkspaceEngine(t)

	code, out := doRequest(t, r, "GET", "/api/files/expand?dir=.", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	if indexed, ok := out["indexed"].([]any); !ok || len(indexed) != 0 {
		t.Fatalf("indexed = %#v, want []", out["indexed"])
	}
	if unindexed, ok := out["unindexed"].([]any); !ok || len(unindexed) != 0 {
		t.Fatalf("unindexed = %#v, want []", out["unindexed"])
	}
}
