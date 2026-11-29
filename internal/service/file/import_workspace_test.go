package file_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/testdb"
)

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
