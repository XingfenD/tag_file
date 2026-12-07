package main

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// repoImport is the import prefix presentation layers must not reach: cmd/
// talks to internal/service only, never straight to the repository layer.
const repoImport = "github.com/XingfenD/tag_file/internal/repository"

// TestCmdNoRepositoryImports walks every Go file under cmd/ (tests included)
// and fails with the offending file list if any reaches the repository layer.
func TestCmdNoRepositoryImports(t *testing.T) {
	fset := token.NewFileSet()
	scanned := 0
	var offenders []string

	err := filepath.WalkDir("..", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		f, perr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if perr != nil {
			return perr
		}
		scanned++
		for _, imp := range f.Imports {
			if strings.Contains(strings.Trim(imp.Path.Value, `"`), repoImport) {
				offenders = append(offenders, path)
				break
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk cmd/: %v", err)
	}
	// A broken working directory would make the walk find nothing and pass by
	// accident.
	if scanned == 0 {
		t.Fatal("scanned no Go files; the layering walk is not looking at cmd/")
	}
	if len(offenders) > 0 {
		t.Errorf("cmd/ files importing %s:\n  %s", repoImport, strings.Join(offenders, "\n  "))
	}
}
