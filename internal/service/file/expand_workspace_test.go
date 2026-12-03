package file_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/service/serr"
	"github.com/XingfenD/tag_file/internal/testdb"
)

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
