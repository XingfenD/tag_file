package file_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/model"
	repoFile "github.com/XingfenD/tag_file/internal/repository/file"
	"github.com/XingfenD/tag_file/internal/service/file"
	"github.com/XingfenD/tag_file/internal/testdb"
)

func TestFileService_SetFileTagDone(t *testing.T) {
	db := testdb.New(t)
	a := app.New(db)
	repo := repoFile.NewRepository(db)
	f, err := repo.Create().SetPath("a/b.jpg").SetName("b.jpg").Exec()
	if err != nil {
		t.Fatalf("create file: %v", err)
	}

	svc := a.File

	if _, err := svc.SetFileTagDone("missing.jpg", true); err == nil {
		t.Fatal("expected error for unregistered file")
	}

	got, err := svc.SetFileTagDone(f.FilePath, true)
	if err != nil {
		t.Fatalf("mark done: %v", err)
	}
	if !got.TagDone {
		t.Fatal("expected TagDone=true")
	}

	got, err = svc.SetFileTagDone(f.FilePath, false)
	if err != nil {
		t.Fatalf("unmark done: %v", err)
	}
	if got.TagDone {
		t.Fatal("expected TagDone=false")
	}
}

// TestDiffUnindexedReportsUnreadableDir pins that a directory the walk
// cannot enter lands in result.Errors instead of vanishing from the report.
func TestDiffUnindexedReportsUnreadableDir(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permission bits")
	}
	ws := t.TempDir()
	hidden := filepath.Join(ws, "private")
	if err := os.Mkdir(hidden, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(hidden, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := os.Chmod(hidden, 0o000); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	t.Cleanup(func() { os.Chmod(hidden, 0o755) })

	db := testdb.New(t)
	a := app.New(db, app.WithWorkspace(ws, filepath.Join(ws, ".tagfile")))

	result, err := a.File.DiffUnindexed(".", true)
	if err != nil {
		t.Fatalf("DiffUnindexed: %v", err)
	}
	if len(result.Errors) == 0 {
		t.Errorf("result.Errors = %v, want the unreadable directory reported", result.Errors)
	}
}

func mkdir(t *testing.T, rel string) {
	t.Helper()
	if err := os.MkdirAll(rel, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", rel, err)
	}
}

func setScanExclude(t *testing.T, patterns ...string) {
	t.Helper()
	data, err := json.Marshal(patterns)
	if err != nil {
		t.Fatalf("marshal patterns: %v", err)
	}
	if err := graphOf(t).db.Model(&model.Config{}).
		Where("config_name = ?", "scan_exclude").
		Update("config_value", string(data)).Error; err != nil {
		t.Fatalf("update scan_exclude: %v", err)
	}
}

// The typeahead must suggest exactly the directories a scan would walk:
// configured-away and hidden subtrees are pruned whole, a parent is listed
// before its children, and the root itself is not a candidate.
func TestSuggestDirs_PrunesExcludedTrees(t *testing.T) {
	setupWorkspace(t)
	for _, rel := range []string{
		"empty",
		"photos/2026",
		"photos/.thumbs",
		"cache/old",
		".cache/deep",
	} {
		mkdir(t, rel)
	}
	setScanExclude(t, `^\.`, `^cache$`)

	got, err := workspaceSvc(t).SuggestDirs(0)
	if err != nil {
		t.Fatalf("SuggestDirs: %v", err)
	}
	want := []string{"empty", "photos", "photos/2026"}
	if !samePaths(got, want) {
		t.Fatalf("dirs = %v, want %v", got, want)
	}
}

// The cap keeps the payload bounded without reordering what it does return.
func TestSuggestDirs_RespectsLimit(t *testing.T) {
	setupWorkspace(t)
	for _, rel := range []string{"a", "b", "c"} {
		mkdir(t, rel)
	}

	got, err := workspaceSvc(t).SuggestDirs(2)
	if err != nil {
		t.Fatalf("SuggestDirs: %v", err)
	}
	want := []string{"a", "b"}
	if !samePaths(got, want) {
		t.Fatalf("dirs = %v, want %v", got, want)
	}
}

func TestSuggestDirs_WalksTheWorkspaceRootNotTheProcessCwd(t *testing.T) {
	root := t.TempDir()
	t.Chdir(t.TempDir())
	mkdir(t, filepath.Join(root, "photos", "2026"))

	a := app.New(testdb.New(t), app.WithWorkspace(root, filepath.Join(root, ".tagfile")))
	a.Boot(filepath.Join(t.TempDir(), "config_migrations"))

	got, err := a.File.SuggestDirs(0)
	if err != nil {
		t.Fatalf("SuggestDirs: %v", err)
	}
	want := []string{"photos", "photos/2026"}
	if !samePaths(got, want) {
		t.Fatalf("dirs = %v, want %v", got, want)
	}
}

// newName is joined straight onto the file's directory, so a name carrying a
// separator moves the file out of the tree and stores a file_name that no
// longer matches how it is listed.
func TestRenameFile_RejectsPathSeparators(t *testing.T) {
	ws := setupWorkspace(t)

	if err := os.WriteFile(filepath.Join(ws, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(ws, "elsewhere"), 0o755); err != nil {
		t.Fatal(err)
	}

	svc := workspaceSvc(t)
	f, err := svc.ImportFile("a.txt")
	if err != nil {
		t.Fatalf("import: %v", err)
	}

	for _, bad := range []string{"../elsewhere/a.txt", "elsewhere/a.txt", "..", "."} {
		if _, err := svc.RenameFile(f.FilePath, bad); err == nil {
			t.Errorf("RenameFile(%q) succeeded, want a rejection", bad)
		}
		if _, statErr := os.Stat(filepath.Join(ws, "elsewhere", "a.txt")); statErr == nil {
			t.Fatalf("file escaped into elsewhere/ for name %q", bad)
		}
	}

	var got model.File
	if err := graphOf(t).db.First(&got, f.FileID).Error; err != nil {
		t.Fatalf("reload file: %v", err)
	}
	if got.FilePath != "a.txt" || got.FileName != "a.txt" {
		t.Fatalf("record changed: path=%q name=%q, want a.txt/a.txt", got.FilePath, got.FileName)
	}
	if _, statErr := os.Stat(filepath.Join(ws, "a.txt")); statErr != nil {
		t.Fatalf("original file moved: %v", statErr)
	}

	renamed, err := svc.RenameFile("a.txt", "b.txt")
	if err != nil {
		t.Fatalf("plain rename: %v", err)
	}
	if renamed.FilePath != "b.txt" || renamed.FileName != "b.txt" {
		t.Fatalf("renamed = %q/%q, want b.txt/b.txt", renamed.FilePath, renamed.FileName)
	}
	if _, statErr := os.Stat(filepath.Join(ws, "b.txt")); statErr != nil {
		t.Fatalf("file on disk not renamed: %v", statErr)
	}
}

// A file copied in from outside the workspace must get a default group;
// without one it can never be untagged.
func TestImportFile_OutsideCopy_GetsDefaultGroup(t *testing.T) {
	ws := setupWorkspace(t)

	outside := t.TempDir()
	src := filepath.Join(outside, "y.jpg")
	if err := os.WriteFile(src, []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}

	svc := workspaceSvc(t)
	f, err := svc.ImportFile(src)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(ws, "y.jpg")); statErr != nil {
		t.Fatalf("file was not copied into the workspace: %v", statErr)
	}

	groups, err := svc.ListGroups(f.FilePath)
	if err != nil {
		t.Fatalf("list groups: %v", err)
	}
	if len(groups) != 1 || !groups[0].IsDefault {
		t.Fatalf("groups = %+v, want exactly one default group", groups)
	}
}

func TestBuildTreeFromDB_LeavesCarryFileID(t *testing.T) {
	setupWorkspace(t)
	f := seedFile(t, "a/b.txt", 0, false)
	svc := workspaceSvc(t)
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
	svc := workspaceSvc(t)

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
