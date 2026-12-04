package file_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/serr"
	"github.com/XingfenD/tag_file/internal/testdb"
	"gorm.io/gorm"
)

// probeReader reports the first moment io.Copy asks for bytes: the staging file
// must already exist then, which proves the cleanup path below runs after the
// upload was written to disk.
type probeReader struct {
	check func()
	done  bool
	data  []byte
}

func (p *probeReader) Read(b []byte) (int, error) {
	if !p.done {
		p.done = true
		p.check()
	}
	if len(p.data) == 0 {
		return 0, io.EOF
	}
	n := copy(b, p.data)
	p.data = p.data[n:]
	return n, nil
}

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
	workspace := func(t *testing.T) (*app.App, *gorm.DB, string) {
		t.Helper()
		ws := t.TempDir()
		db := testdb.New(t)
		return app.New(db, app.WithWorkspace(ws, filepath.Join(ws, ".tagfile"))), db, ws
	}

	t.Run("stages and indexes", func(t *testing.T) {
		a, _, ws := workspace(t)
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
		a, _, ws := workspace(t)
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
		a, db, _ := workspace(t)
		if err := db.Create(&model.File{FilePath: "pic.jpg", FileName: "pic.jpg"}).Error; err != nil {
			t.Fatal(err)
		}
		if _, err := a.File.ImportUploaded("pic.jpg", strings.NewReader("new")); !errors.Is(err, serr.Conflict) {
			t.Fatalf("ImportUploaded(stale index row) = %v, want serr.Conflict", err)
		}
		var count int64
		if err := db.Model(&model.File{}).Where("file_path = ?", "pic.jpg").Count(&count).Error; err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Fatalf("file rows for pic.jpg = %d, want 1", count)
		}
	})

	t.Run("index failure removes the staged file", func(t *testing.T) {
		a, db, ws := workspace(t)
		// 建默认组时失败：文件已经落盘，清理逻辑必须把它删掉。
		if err := db.Migrator().DropTable(&model.TagGroup{}); err != nil {
			t.Fatalf("drop tag_groups: %v", err)
		}
		staged := false
		body := &probeReader{
			check: func() {
				_, statErr := os.Stat(filepath.Join(ws, "broken.jpg"))
				staged = statErr == nil
			},
			data: []byte("x"),
		}
		if _, err := a.File.ImportUploaded("broken.jpg", body); err == nil {
			t.Fatal("ImportUploaded with broken indexing = nil error, want failure")
		}
		if !staged {
			t.Fatal("staging file did not exist when indexing started")
		}
		if _, statErr := os.Stat(filepath.Join(ws, "broken.jpg")); !os.IsNotExist(statErr) {
			t.Fatalf("staged file left behind after index failure: %v", statErr)
		}
	})

	t.Run("rejects names that are not a plain filename", func(t *testing.T) {
		a, _, ws := workspace(t)
		for _, name := range []string{"", ".", "..", "/", "dir/pic.jpg", `dir\pic.jpg`, "bad\x00name"} {
			if _, err := a.File.ImportUploaded(name, strings.NewReader("x")); !errors.Is(err, serr.Invalid) {
				t.Errorf("ImportUploaded(%q) = %v, want serr.Invalid", name, err)
			}
		}
		if _, err := a.File.ImportUploaded("nil.jpg", nil); !errors.Is(err, serr.Invalid) {
			t.Errorf("ImportUploaded with nil reader = %v, want serr.Invalid", err)
		}
		entries, err := os.ReadDir(ws)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Fatalf("invalid uploads left files behind: %v", entries)
		}
	})
}
