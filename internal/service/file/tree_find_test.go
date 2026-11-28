package file_test

import (
	"testing"

	"github.com/XingfenD/tag_file/internal/service/file"
)

func TestBuildTreeFromDB_LeavesCarryFileID(t *testing.T) {
	setupWorkspace(t)
	f := seedFile(t, "a/b.txt", 0, false)
	svc := file.NewService()
	nodes, err := svc.BuildTreeFromDB()
	if err != nil {
		t.Fatal(err)
	}
	var leaf *file.TreeNode
	for _, n := range nodes {
		if n.Name == "a" && n.IsDir && len(n.Children) == 1 {
			leaf = n.Children[0]
		}
	}
	if leaf == nil || leaf.Name != "b.txt" {
		t.Fatalf("leaf b.txt not found in tree: %+v", nodes)
	}
	if leaf.FileID != f.FileID {
		t.Fatalf("leaf.FileID = %d, want %d", leaf.FileID, f.FileID)
	}
}

func TestFindByIDs_BatchLookup(t *testing.T) {
	setupWorkspace(t)
	f1 := seedFile(t, "x.txt", 0, false)
	seedFile(t, "y.txt", 0, false)
	f3 := seedFile(t, "z.txt", 0, false)
	svc := file.NewService()

	files, err := svc.FindByIDs([]uint{f1.FileID, f3.FileID, 9999})
	if err != nil {
		t.Fatal(err)
	}
	got := map[uint]bool{}
	for _, f := range files {
		got[f.FileID] = true
	}
	if len(files) != 2 || !got[f1.FileID] || !got[f3.FileID] {
		t.Fatalf("FindByIDs returned %d rows %v, want x.txt and z.txt only", len(files), got)
	}

	empty, err := svc.FindByIDs(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(empty) != 0 {
		t.Fatalf("FindByIDs(nil) returned %d rows, want 0", len(empty))
	}
}
