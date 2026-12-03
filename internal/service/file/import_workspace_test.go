package file_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/serr"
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

func TestImportUploaded_StagesIndexesAndCleansUpOnConflictOrError(t *testing.T) {
	workspace := func(t *testing.T) (*app.App, string) {
		t.Helper()
		ws := t.TempDir()
		return app.New(testdb.New(t), app.WithWorkspace(ws, filepath.Join(ws, ".tagfile"))), ws
	}

	t.Run("stages and indexes", func(t *testing.T) {
		a, ws := workspace(t)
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
		a, ws := workspace(t)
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
		a, _ := workspace(t)
		if err := a.DB.Create(&model.File{FilePath: "pic.jpg", FileName: "pic.jpg"}).Error; err != nil {
			t.Fatal(err)
		}
		if _, err := a.File.ImportUploaded("pic.jpg", strings.NewReader("new")); !errors.Is(err, serr.Conflict) {
			t.Fatalf("ImportUploaded(stale index row) = %v, want serr.Conflict", err)
		}
		var count int64
		if err := a.DB.Model(&model.File{}).Where("file_path = ?", "pic.jpg").Count(&count).Error; err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Fatalf("file rows for pic.jpg = %d, want 1", count)
		}
	})

	t.Run("index failure removes the staged file", func(t *testing.T) {
		a, ws := workspace(t)
		sqlDB, err := a.DB.DB()
		if err != nil {
			t.Fatal(err)
		}
		if err := sqlDB.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := a.File.ImportUploaded("broken.jpg", strings.NewReader("x")); err == nil {
			t.Fatal("ImportUploaded with closed db = nil error, want failure")
		}
		if _, statErr := os.Stat(filepath.Join(ws, "broken.jpg")); !os.IsNotExist(statErr) {
			t.Fatalf("staged file left behind after index failure: %v", statErr)
		}
	})
}
