package service_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// serviceRepoAllow lists the only foreign repositories a service package may
// import. A service normally owns exactly one repository; file/taggroup is the
// exception because taggroup.Service was retired onto file.Service.
var serviceRepoAllow = map[string]map[string]bool{
	"file": {"taggroup": true},
}

// TestServiceUsesOwnRepository keeps cross-domain repository access from
// creeping back in: each service talks to sibling services, not their tables.
func TestServiceUsesOwnRepository(t *testing.T) {
	const repoPrefix = "github.com/XingfenD/tag_file/internal/repository/"
	fset := token.NewFileSet()
	scanned := 0
	var offenders []string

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
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		dir := filepath.Dir(path)
		if dir == "." {
			return nil
		}
		scanned++
		svc := strings.Split(filepath.ToSlash(dir), "/")[0]

		file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range file.Imports {
			imported, err := strconv.Unquote(spec.Path.Value)
			if err != nil || !strings.HasPrefix(imported, repoPrefix) {
				continue
			}
			repo := strings.Split(strings.TrimPrefix(imported, repoPrefix), "/")[0]
			if repo == svc || serviceRepoAllow[svc][repo] {
				continue
			}
			offenders = append(offenders, fmt.Sprintf("%s: service/%s imports repository/%s", path, svc, repo))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk internal/service: %v", err)
	}
	if scanned == 0 {
		t.Fatal("scanned no service files; the layering walk is not looking at internal/service")
	}
	if len(offenders) > 0 {
		t.Errorf("service packages must not import another domain's repository:\n  %s",
			strings.Join(offenders, "\n  "))
	}
}

// Service code owns domain rules and talks to repositories, never to a
// *gorm.DB. Transaction handles are passed through to repo.WithTx; keeping the
// query/write methods out of this layer stops SQL from leaking back in.
func TestServiceDoesNotCallRawDB(t *testing.T) {
	fset := token.NewFileSet()
	scanned := 0
	var offenders []string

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
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		scanned++

		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			var receiver string
			switch x := sel.X.(type) {
			case *ast.Ident:
				receiver = x.Name
			case *ast.SelectorExpr:
				receiver = x.Sel.Name
			}
			if receiver == "db" || receiver == "tx" {
				offenders = append(offenders, fmt.Sprintf("%s: %s.%s", fset.Position(call.Pos()), receiver, sel.Sel.Name))
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("walk internal/service: %v", err)
	}
	if scanned == 0 {
		t.Fatal("scanned no service files; the layering walk is not looking at internal/service")
	}
	if len(offenders) > 0 {
		t.Errorf("service code calls a raw DB handle; move the query into a repository:\n  %s",
			strings.Join(offenders, "\n  "))
	}
}
