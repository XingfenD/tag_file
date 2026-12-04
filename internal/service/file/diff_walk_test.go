package file_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/testdb"
)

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
