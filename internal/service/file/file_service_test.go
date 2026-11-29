package file_test

import (
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	repoFile "github.com/XingfenD/tag_file/internal/repository/file"
	"github.com/XingfenD/tag_file/internal/testdb"
)

func TestFileService_SetFileTagDone(t *testing.T) {
	db := testdb.New(t)
	a := app.New(db)
	repo := repoFile.NewRepository(db)
	f, err := repo.Create().SetPath("a/b.jpg").SetName("b.jpg").Exec()
	if err != nil {
		t.Fatalf("create file: %v", err)
	}

	svc := a.File

	if _, err := svc.SetFileTagDone("missing.jpg", true); err == nil {
		t.Fatal("expected error for unregistered file")
	}

	got, err := svc.SetFileTagDone(f.FilePath, true)
	if err != nil {
		t.Fatalf("mark done: %v", err)
	}
	if !got.TagDone {
		t.Fatal("expected TagDone=true")
	}

	got, err = svc.SetFileTagDone(f.FilePath, false)
	if err != nil {
		t.Fatalf("unmark done: %v", err)
	}
	if got.TagDone {
		t.Fatal("expected TagDone=false")
	}
}
