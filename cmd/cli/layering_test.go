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
// The literal is built at runtime so this guard file never trips its own scan.
const repoImport = "github.com/XingfenD/tag_file/internal/" + "repository"

// TestCmdNoRepositoryImports walks every Go file under cmd/ (tests included)
// and fails with the offending file list if any reaches the repository layer.
func TestCmdNoRepositoryImports(t *testing.T) {
	fset := token.NewFileSet()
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
	if len(offenders) > 0 {
		t.Errorf("cmd/ files importing %s:\n  %s", repoImport, strings.Join(offenders, "\n  "))
	}
}
