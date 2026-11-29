package file_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/model"
	repoFile "github.com/XingfenD/tag_file/internal/repository/file"
	"github.com/XingfenD/tag_file/internal/testdb"
	"gorm.io/gorm"
)

// failOn makes every UPDATE of table fail, so a two-write operation can be
// observed half-way through.
func failOn(t *testing.T, db *gorm.DB, table string) {
	t.Helper()
	if err := db.Callback().Update().Before("gorm:update").Register("test:fail_"+table, func(tx *gorm.DB) {
		if tx.Statement.Table == table {
			tx.AddError(errors.New("injected update failure on " + table))
		}
	}); err != nil {
		t.Fatalf("register callback: %v", err)
	}
}

func countRows(t *testing.T, db *gorm.DB, v any, where string, args ...any) int64 {
	t.Helper()
	var n int64
	q := db.Model(v)
	if where != "" {
		q = q.Where(where, args...)
	}
	if err := q.Count(&n).Error; err != nil {
		t.Fatalf("count rows: %v", err)
	}
	return n
}

// TagFile writes the association and the denormalised File.TagCnt. When the
// second write fails the first must not survive: a row that counts for nothing
// is exactly the drift the counter invariant forbids.
func TestTagFileRollsBackAssociationWhenCounterUpdateFails(t *testing.T) {
	db := testdb.New(t)
	a := app.New(db)
	repo := repoFile.NewRepository(db)

	f, err := repo.Create().SetPath("a.jpg").SetName("a.jpg").Exec()
	if err != nil {
		t.Fatalf("seed file: %v", err)
	}
	cat := model.TagCategory{CategoryName: "类型"}
	if err := db.Create(&cat).Error; err != nil {
		t.Fatalf("seed category: %v", err)
	}
	tag := model.Tag{CategoryID: cat.CategoryID, TagName: "t"}
	if err := db.Create(&tag).Error; err != nil {
		t.Fatalf("seed tag: %v", err)
	}

	failOn(t, db, "files")

	if err := a.File.TagFile(f.FilePath, tag.TagID, ""); err == nil {
		t.Fatal("TagFile must report the failed counter update instead of swallowing it")
	}
	if n := countRows(t, db, &model.TagGroupTag{}, "file_id = ?", f.FileID); n != 0 {
		t.Errorf("association rows = %d after rollback, want 0", n)
	}
	if n := countRows(t, db, &model.TagGroup{}, "file_id = ?", f.FileID); n != 0 {
		t.Errorf("lazily created default group survived the rollback: %d rows", n)
	}
}

// UntagFile removes the association and decrements the counter; a failed
// decrement must leave the association in place.
func TestUntagFileRollsBackRemovalWhenCounterUpdateFails(t *testing.T) {
	db := testdb.New(t)
	a := app.New(db)
	repo := repoFile.NewRepository(db)

	f, err := repo.Create().SetPath("b.jpg").SetName("b.jpg").Exec()
	if err != nil {
		t.Fatalf("seed file: %v", err)
	}
	cat := model.TagCategory{CategoryName: "类型"}
	if err := db.Create(&cat).Error; err != nil {
		t.Fatalf("seed category: %v", err)
	}
	tag := model.Tag{CategoryID: cat.CategoryID, TagName: "t"}
	if err := db.Create(&tag).Error; err != nil {
		t.Fatalf("seed tag: %v", err)
	}
	group := model.TagGroup{FileID: f.FileID, GroupName: "default", IsDefault: true}
	if err := db.Create(&group).Error; err != nil {
		t.Fatalf("seed group: %v", err)
	}
	if err := db.Create(&model.TagGroupTag{GroupID: group.GroupID, FileID: f.FileID, TagID: tag.TagID}).Error; err != nil {
		t.Fatalf("seed association: %v", err)
	}

	failOn(t, db, "files")

	if err := a.File.UntagFile(f.FilePath, tag.TagID, ""); err == nil {
		t.Fatal("UntagFile must report the failed counter update instead of swallowing it")
	}
	if n := countRows(t, db, &model.TagGroupTag{}, "file_id = ?", f.FileID); n != 1 {
		t.Errorf("association rows = %d after rollback, want the original 1", n)
	}
}

// A scan that cannot create the default groups for its new rows must not
// commit the rows either: every indexed file owns a default group.
func TestScanDirectoryIsAtomicWhenDefaultGroupsFail(t *testing.T) {
	setupWorkspace(t)
	touch(t, "incoming/a.jpg")

	db := wsApp.DB
	if err := db.Migrator().DropTable(&model.TagGroup{}); err != nil {
		t.Fatalf("drop tag_groups: %v", err)
	}

	if _, err := workspaceSvc(t).ScanDirectoryOptions("incoming", true); err == nil {
		t.Fatal("scan must report the failed default-group insert")
	}
	if n := countRows(t, db, &model.File{}, ""); n != 0 {
		t.Errorf("files committed without their default group: %d rows", n)
	}
}

// ImportFile likewise: the copied file may exist, but the index row and its
// default group commit together or not at all.
func TestImportFileIsAtomicWhenDefaultGroupFails(t *testing.T) {
	setupWorkspace(t)

	outside := t.TempDir()
	src := filepath.Join(outside, "pic.jpg")
	if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}

	db := wsApp.DB
	if err := db.Migrator().DropTable(&model.TagGroup{}); err != nil {
		t.Fatalf("drop tag_groups: %v", err)
	}

	if _, err := workspaceSvc(t).ImportFile(src); err == nil {
		t.Fatal("import must report the failed default-group insert")
	}
	if n := countRows(t, db, &model.File{}, ""); n != 0 {
		t.Errorf("imported file row survived the rollback: %d rows", n)
	}
}
