package file

import (
	"os"
	"path/filepath"
	"testing"
)

// TestNewServicePropagatesWorkspaceError pins the constructor guarantee: when
// the workspace root cannot be resolved to an absolute path, construction
// fails instead of installing a service whose stored paths mean nothing.
func TestNewServicePropagatesWorkspaceError(t *testing.T) {
	orig, err := os.Getwd()
	if err != nil {
		t.Skipf("no usable working directory: %v", err)
	}
	gone := t.TempDir()
	if err := os.Chdir(gone); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	if err := os.RemoveAll(gone); err != nil {
		t.Fatalf("remove cwd: %v", err)
	}
	t.Cleanup(func() { os.Chdir(orig) })

	// macOS resolves getcwd(3) even for an unlinked directory, so the premise
	// only holds on platforms whose getcwd rejects a deleted cwd.
	if _, err := filepath.Abs("relative-root"); err == nil {
		t.Skip("platform still resolves relative paths after the working directory is removed")
	}

	if _, err := NewService(nil, nil, nil, nil, "relative-root", ""); err == nil {
		t.Fatal("NewService with unresolvable workspace root: want error, got nil")
	}
}
