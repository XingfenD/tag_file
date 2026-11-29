package pkg_test

// The layering rule this repository keeps: pkg/* is reusable outside tag_file
// and therefore must never import internal/*. This test makes the rule
// permanent instead of a convention that erodes one convenient import at a
// time.

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const internalPrefix = "github.com/XingfenD/tag_file/internal"

func TestPkgDoesNotImportInternal(t *testing.T) {
	fset := token.NewFileSet()
	scanned := 0

	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if path != "." && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == "testdata") {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		scanned++

		file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range file.Imports {
			imported, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				t.Errorf("%s: unquote import %s: %v", path, spec.Path.Value, err)
				continue
			}
			if imported == internalPrefix || strings.HasPrefix(imported, internalPrefix+"/") {
				t.Errorf("%s imports %s; packages under pkg/ must not depend on internal/", path, imported)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("scan pkg/: %v", err)
	}
	// A broken working directory would make the walk find nothing and pass by
	// accident.
	if scanned == 0 {
		t.Fatal("scanned no Go files; the layering walk is not looking at pkg/")
	}
}
