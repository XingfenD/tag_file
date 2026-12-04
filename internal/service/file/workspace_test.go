package file_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/file"
	"github.com/XingfenD/tag_file/internal/service/serr"
	"github.com/XingfenD/tag_file/internal/testdb"
	"gorm.io/gorm"
)

// The service resolves stored paths against the workspace it was given, so a
// caller never has to move the process working directory to reach another
// workspace.
func TestFileServiceUsesInjectedWorkspace(t *testing.T) {
	ws := t.TempDir()
	meta := filepath.Join(t.TempDir(), "meta")
	if err := os.MkdirAll(filepath.Join(ws, "incoming"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(ws, "incoming", "a.jpg"), []byte("x"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	// A different working directory proves nothing is read from the process.
	other := t.TempDir()
	t.Chdir(other)

	a := app.New(testdb.New(t), app.WithWorkspace(ws, meta))
	if got := a.File.WorkspaceRoot(); got != ws {
		t.Fatalf("WorkspaceRoot() = %q, want %q", got, ws)
	}

	result, err := a.File.ScanDirectoryOptions(filepath.Join(ws, "incoming"), true)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if result.FilesAdded != 1 {
		t.Fatalf("FilesAdded = %d, want 1", result.FilesAdded)
	}

	files, err := a.File.ListPathsUnder("incoming", true)
	if err != nil || len(files) != 1 {
		t.Fatalf("ListPathsUnder = %v, %v; want the one indexed file", files, err)
	}
	if files[0].FilePath != "incoming/a.jpg" {
		t.Errorf("stored path = %q, want the workspace-relative incoming/a.jpg", files[0].FilePath)
	}
	if _, err := os.Stat(filepath.Join(meta, "scan_state")); err != nil {
		t.Errorf("scan state not written under the injected meta dir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(other, ".tagfile")); err == nil {
		t.Error("scan wrote state under the process working directory")
	}
}

// setupWorkspace registers the service graph and its database handle for the
// current test; graphOf walks the subtest name toward its nearest ancestor to
// read them back, so no test sees another test's state.
type wsGraph struct {
	app *app.App
	db  *gorm.DB
}

var wsGraphs sync.Map

// newTestApp builds one isolated graph and returns its database handle too.
func newTestApp(t *testing.T) (*app.App, *gorm.DB) {
	t.Helper()
	db := testdb.New(t)
	return app.New(db), db
}

// workspaceSvc returns the file service of that graph.
func workspaceSvc(t *testing.T) *file.Service {
	t.Helper()
	return graphOf(t).app.File
}

// setupWorkspace turns a throwaway directory into the tagging workspace and
// makes it the process working directory, which is the basis every stored
// file_path is resolved against. Boot runs here for the same reason the
// binaries run it: the seeded scan_exclude patterns have to be in play.
func setupWorkspace(t *testing.T) string {
	t.Helper()
	ws := t.TempDir()
	t.Chdir(ws)
	db := testdb.New(t)
	a := app.New(db)
	a.Boot(filepath.Join(t.TempDir(), "config_migrations"))
	g := &wsGraph{app: a, db: db}
	wsGraphs.Store(t.Name(), g)
	t.Cleanup(func() { wsGraphs.Delete(t.Name()) })
	return ws
}

func graphOf(t *testing.T) *wsGraph {
	t.Helper()
	for name := t.Name(); name != ""; {
		if v, ok := wsGraphs.Load(name); ok {
			return v.(*wsGraph)
		}
		if i := strings.LastIndex(name, "/"); i >= 0 {
			name = name[:i]
		} else {
			break
		}
	}
	t.Fatal("no workspace graph for this test; call setupWorkspace first")
	return nil
}

func touch(t *testing.T, rel string) {
	t.Helper()
	abs := filepath.Join(".", rel)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", rel, err)
	}
	if err := os.WriteFile(abs, []byte("x"), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

func storedPaths(t *testing.T) []string {
	t.Helper()
	var paths []string
	if err := graphOf(t).db.Model(&model.File{}).Order("file_path").Pluck("file_path", &paths).Error; err != nil {
		t.Fatalf("pluck paths: %v", err)
	}
	return paths
}

func samePaths(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// A scan of a subdirectory must still key files by their workspace-relative
// path: the tree, detail and raw endpoints all resolve stored paths against the
// working directory, and the index-dedup map compares stored paths.
func TestScanSubdir_StoresWorkspaceRelativePaths(t *testing.T) {
	setupWorkspace(t)
	touch(t, "top.jpg")
	touch(t, filepath.Join("media", "a.jpg"))
	touch(t, filepath.Join("media", "deep", "b.jpg"))

	svc := workspaceSvc(t)
	if _, err := svc.ScanDirectoryOptions("media", true); err != nil {
		t.Fatalf("scan media: %v", err)
	}

	want := []string{
		filepath.Join("media", "a.jpg"),
		filepath.Join("media", "deep", "b.jpg"),
	}
	got := storedPaths(t)
	if !samePaths(got, want) {
		t.Fatalf("stored paths = %v, want %v", got, want)
	}

	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for _, p := range got {
		if _, statErr := os.Stat(filepath.Join(cwd, p)); statErr != nil {
			t.Errorf("stored path %q does not resolve to a file on disk: %v", p, statErr)
		}
	}
}

// Scanning the whole workspace after a subdirectory scan must recognise the
// files that scan already indexed instead of adding a second row per file.
func TestScanSubdir_ThenScanRoot_DoesNotDuplicateRows(t *testing.T) {
	setupWorkspace(t)
	touch(t, "top.jpg")
	touch(t, filepath.Join("media", "a.jpg"))

	svc := workspaceSvc(t)
	if _, err := svc.ScanDirectoryOptions("media", true); err != nil {
		t.Fatalf("scan media: %v", err)
	}
	if _, err := svc.ScanDirectoryOptions(".", true); err != nil {
		t.Fatalf("scan root: %v", err)
	}

	want := []string{filepath.Join("media", "a.jpg"), "top.jpg"}
	got := storedPaths(t)
	if !samePaths(got, want) {
		t.Fatalf("stored paths = %v, want %v", got, want)
	}
}

func TestDiffSubdir_RecognisesIndexedFiles(t *testing.T) {
	setupWorkspace(t)
	touch(t, filepath.Join("media", "a.jpg"))

	svc := workspaceSvc(t)
	if _, err := svc.ScanDirectoryOptions("media", true); err != nil {
		t.Fatalf("scan media: %v", err)
	}
	touch(t, filepath.Join("media", "late.jpg"))

	result, err := svc.DiffUnindexed("media", true)
	if err != nil {
		t.Fatalf("diff: %v", err)
	}
	// The report has to name files by the same key the index uses, otherwise
	// nothing that consumes it can act on the entry.
	want := []string{filepath.Join("media", "late.jpg")}
	if !samePaths(result.Unindexed, want) {
		t.Fatalf("unindexed = %v, want %v", result.Unindexed, want)
	}
}

func TestScanOutsideWorkspace_IsRejected(t *testing.T) {
	setupWorkspace(t)
	outside := t.TempDir()
	touchAt(t, outside, "loose.jpg")

	svc := workspaceSvc(t)
	if _, err := svc.ScanDirectoryOptions(outside, true); err == nil {
		t.Fatal("expected an error scanning outside the workspace, got nil")
	}
	if n := len(storedPaths(t)); n != 0 {
		t.Fatalf("rejected scan left %d rows behind", n)
	}
}

func touchAt(t *testing.T, dir, rel string) {
	t.Helper()
	abs := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", abs, err)
	}
	if err := os.WriteFile(abs, []byte("x"), 0o644); err != nil {
		t.Fatalf("write %s: %v", abs, err)
	}
}

// The single-level expand must honour the same scan_exclude rules as a scan:
// a directory listing that suggests a file the scanner would skip turns the
// tree into a second, drifting definition of what belongs in the workspace.
func TestExpandDirAppliesConfiguredScanExclude(t *testing.T) {
	setupWorkspace(t)
	touch(t, "media/keep.jpg")
	touch(t, "media/secret.jpg")
	touch(t, "media/.hidden.jpg")

	if err := graphOf(t).app.Config.Set("scan_exclude", `["^secret","^\\."]`); err != nil {
		t.Fatalf("set scan_exclude: %v", err)
	}

	contents, err := workspaceSvc(t).ExpandDir("media")
	if err != nil {
		t.Fatalf("expand: %v", err)
	}
	var names []string
	for _, u := range contents.Unindexed {
		names = append(names, u.Name)
	}
	sort.Strings(names)
	if len(names) != 1 || names[0] != "keep.jpg" {
		t.Errorf("unindexed = %v, want [keep.jpg] (secret and hidden excluded)", names)
	}
}

// Expanding a directory and scanning it must agree on a file's type, because
// both feed the same media-kind decision downstream.
func TestExpandDirAgreesWithScanOnFileType(t *testing.T) {
	setupWorkspace(t)
	touch(t, "media/a.mkv")

	if _, err := workspaceSvc(t).ScanDirectoryOptions("media", true); err != nil {
		t.Fatalf("scan: %v", err)
	}
	touch(t, "media/b.mkv")

	contents, err := workspaceSvc(t).ExpandDir("media")
	if err != nil {
		t.Fatalf("expand: %v", err)
	}
	var unindexed string
	for _, u := range contents.Unindexed {
		if u.Name == "b.mkv" {
			unindexed = u.Type
		}
	}
	var stored string
	for _, f := range contents.Indexed {
		if f.FileName == "a.mkv" {
			stored = f.FileType
		}
	}
	if stored == "" {
		t.Fatalf("scan did not index a.mkv: %+v", contents.Indexed)
	}
	if unindexed != stored {
		t.Errorf("expand type %q != scan type %q for the same extension", unindexed, stored)
	}
}

// ExpandDir reads the filesystem under the injected workspace, so a WebUI
// started with --source elsewhere still lists the right directory.
func TestExpandDirReadsFromTheInjectedWorkspace(t *testing.T) {
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, "media"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(ws, "media", "a.jpg"), []byte("x"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	t.Chdir(t.TempDir())

	a := app.New(testdb.New(t), app.WithWorkspace(ws, filepath.Join(ws, ".tagfile")))
	contents, err := a.File.ExpandDir("media")
	if err != nil {
		t.Fatalf("expand: %v", err)
	}
	if len(contents.Unindexed) != 1 || contents.Unindexed[0].Name != "a.jpg" {
		t.Fatalf("unindexed = %+v, want the workspace's a.jpg", contents.Unindexed)
	}
	if contents.Unindexed[0].Path != "media/a.jpg" {
		t.Errorf("path = %q, want the workspace-relative media/a.jpg", contents.Unindexed[0].Path)
	}
}

// Stored paths only mean anything relative to the workspace root, so an
// argument that resolves outside it is a bad request, not an empty listing.
func TestExpandDir_RejectsOutsideWorkspace(t *testing.T) {
	ws := t.TempDir()
	t.Chdir(t.TempDir())

	a := app.New(testdb.New(t), app.WithWorkspace(ws, filepath.Join(ws, ".tagfile")))

	if _, err := a.File.ExpandDir("../"); !errors.Is(err, serr.Invalid) {
		t.Errorf("ExpandDir(\"../\") = %v, want errors.Is(err, serr.Invalid)", err)
	}

	outside := t.TempDir()
	if _, err := a.File.ExpandDir(outside); !errors.Is(err, serr.Invalid) {
		t.Errorf("ExpandDir(%q) = %v, want errors.Is(err, serr.Invalid)", outside, err)
	}
}

// probeReader reports the first moment io.Copy asks for bytes: the staging file
// must already exist then, which proves the cleanup path below runs after the
// upload was written to disk.
type probeReader struct {
	check func()
	done  bool
	data  []byte
}

func (p *probeReader) Read(b []byte) (int, error) {
	if !p.done {
		p.done = true
		p.check()
	}
	if len(p.data) == 0 {
		return 0, io.EOF
	}
	n := copy(b, p.data)
	p.data = p.data[n:]
	return n, nil
}

// A relative import path means "inside the workspace", like every other path
// the UI sends; it must not be resolved against the process directory.
func TestImportRelativePathResolvesInsideTheWorkspace(t *testing.T) {
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, "incoming"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(ws, "incoming", "a.jpg"), []byte("x"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	t.Chdir(t.TempDir())

	a := app.New(testdb.New(t), app.WithWorkspace(ws, filepath.Join(ws, ".tagfile")))
	f, err := a.File.ImportFile("incoming/a.jpg")
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if f.FilePath != "incoming/a.jpg" {
		t.Errorf("stored path = %q, want the workspace-relative incoming/a.jpg", f.FilePath)
	}
}

func TestImportUploaded_StagesIndexesAndCleansUpOnConflictOrError(t *testing.T) {
	workspace := func(t *testing.T) (*app.App, *gorm.DB, string) {
		t.Helper()
		ws := t.TempDir()
		db := testdb.New(t)
		return app.New(db, app.WithWorkspace(ws, filepath.Join(ws, ".tagfile"))), db, ws
	}

	t.Run("stages and indexes", func(t *testing.T) {
		a, _, ws := workspace(t)
		f, err := a.File.ImportUploaded("pic.jpg", strings.NewReader("pixels"))
		if err != nil {
			t.Fatalf("ImportUploaded: %v", err)
		}
		if f.FilePath != "pic.jpg" {
			t.Fatalf("FilePath = %q, want pic.jpg", f.FilePath)
		}
		body, err := os.ReadFile(filepath.Join(ws, "pic.jpg"))
		if err != nil {
			t.Fatalf("read staged file: %v", err)
		}
		if string(body) != "pixels" {
			t.Fatalf("staged bytes = %q, want pixels", body)
		}
	})

	t.Run("existing name conflicts without overwriting", func(t *testing.T) {
		a, _, ws := workspace(t)
		staged := filepath.Join(ws, "pic.jpg")
		if err := os.WriteFile(staged, []byte("original"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := a.File.ImportUploaded("pic.jpg", strings.NewReader("new")); !errors.Is(err, serr.Conflict) {
			t.Fatalf("ImportUploaded(existing) = %v, want serr.Conflict", err)
		}
		body, err := os.ReadFile(staged)
		if err != nil {
			t.Fatal(err)
		}
		if string(body) != "original" {
			t.Fatalf("existing file overwritten: %q", body)
		}
	})

	t.Run("stale index row without a disk file still conflicts", func(t *testing.T) {
		a, db, _ := workspace(t)
		if err := db.Create(&model.File{FilePath: "pic.jpg", FileName: "pic.jpg"}).Error; err != nil {
			t.Fatal(err)
		}
		if _, err := a.File.ImportUploaded("pic.jpg", strings.NewReader("new")); !errors.Is(err, serr.Conflict) {
			t.Fatalf("ImportUploaded(stale index row) = %v, want serr.Conflict", err)
		}
		var count int64
		if err := db.Model(&model.File{}).Where("file_path = ?", "pic.jpg").Count(&count).Error; err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Fatalf("file rows for pic.jpg = %d, want 1", count)
		}
	})

	t.Run("index failure removes the staged file", func(t *testing.T) {
		a, db, ws := workspace(t)
		// 建默认组时失败：文件已经落盘，清理逻辑必须把它删掉。
		if err := db.Migrator().DropTable(&model.TagGroup{}); err != nil {
			t.Fatalf("drop tag_groups: %v", err)
		}
		staged := false
		body := &probeReader{
			check: func() {
				_, statErr := os.Stat(filepath.Join(ws, "broken.jpg"))
				staged = statErr == nil
			},
			data: []byte("x"),
		}
		if _, err := a.File.ImportUploaded("broken.jpg", body); err == nil {
			t.Fatal("ImportUploaded with broken indexing = nil error, want failure")
		}
		if !staged {
			t.Fatal("staging file did not exist when indexing started")
		}
		if _, statErr := os.Stat(filepath.Join(ws, "broken.jpg")); !os.IsNotExist(statErr) {
			t.Fatalf("staged file left behind after index failure: %v", statErr)
		}
	})

	t.Run("rejects names that are not a plain filename", func(t *testing.T) {
		a, _, ws := workspace(t)
		for _, name := range []string{"", ".", "..", "/", "dir/pic.jpg", `dir\pic.jpg`, "bad\x00name"} {
			if _, err := a.File.ImportUploaded(name, strings.NewReader("x")); !errors.Is(err, serr.Invalid) {
				t.Errorf("ImportUploaded(%q) = %v, want serr.Invalid", name, err)
			}
		}
		if _, err := a.File.ImportUploaded("nil.jpg", nil); !errors.Is(err, serr.Invalid) {
			t.Errorf("ImportUploaded with nil reader = %v, want serr.Invalid", err)
		}
		entries, err := os.ReadDir(ws)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Fatalf("invalid uploads left files behind: %v", entries)
		}
	})
}
