package file_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/testdb"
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
