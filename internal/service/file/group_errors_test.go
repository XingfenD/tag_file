package file_test

import (
	"errors"
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	repoFile "github.com/XingfenD/tag_file/internal/repository/file"
	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/testdb"
	"gorm.io/gorm"
)

// breakGroupQueries makes the n-th (1-based) and every later query whose
// destination is a model.TagGroup fail with the sentinel, so a test can pin
// which lookup the service must report instead of swallow.
func breakGroupQueries(t *testing.T, db *gorm.DB, from int) error {
	t.Helper()
	sentinel := errors.New("injected tag group lookup failure")
	calls := 0
	if err := db.Callback().Query().Before("gorm:query").Register("test.break_group_queries", func(tx *gorm.DB) {
		if _, ok := tx.Statement.Dest.(*model.TagGroup); !ok {
			return
		}
		calls++
		if calls >= from {
			tx.AddError(sentinel)
		}
	}); err != nil {
		t.Fatalf("register callback: %v", err)
	}
	return sentinel
}

func TestCreateGroupReportsLookupFailure(t *testing.T) {
	db := testdb.New(t)
	a := app.New(db)

	file, err := repoFile.NewRepository(db).Create().SetPath("a.txt").SetName("a.txt").Exec()
	if err != nil {
		t.Fatalf("create file: %v", err)
	}
	if _, err := a.File.CreateGroup(file.FilePath, "dup"); err != nil {
		t.Fatalf("seed group: %v", err)
	}

	sentinel := breakGroupQueries(t, db, 1)
	if _, err := a.File.CreateGroup(file.FilePath, "dup"); !errors.Is(err, sentinel) {
		t.Errorf("CreateGroup with broken lookup: got %v, want the lookup failure reported", err)
	}
}

func TestRenameGroupReportsLookupFailure(t *testing.T) {
	db := testdb.New(t)
	a := app.New(db)

	file, err := repoFile.NewRepository(db).Create().SetPath("a.txt").SetName("a.txt").Exec()
	if err != nil {
		t.Fatalf("create file: %v", err)
	}
	ga, err := a.File.CreateGroup(file.FilePath, "a")
	if err != nil {
		t.Fatalf("create group a: %v", err)
	}
	if _, err := a.File.CreateGroup(file.FilePath, "b"); err != nil {
		t.Fatalf("create group b: %v", err)
	}

	// Call 1 is FindGroupByID (succeeds), call 2 the duplicate-name check.
	sentinel := breakGroupQueries(t, db, 2)
	if err := a.File.RenameGroup(file.FilePath, ga.GroupID, "b"); !errors.Is(err, sentinel) {
		t.Errorf("RenameGroup with broken dup lookup: got %v, want the lookup failure reported", err)
	}
	// The rename must not have landed either way.
	groups, err := a.File.ListGroups(file.FilePath)
	if err != nil {
		t.Fatalf("list groups: %v", err)
	}
	for _, g := range groups {
		if g.GroupName == "b" && g.GroupID == ga.GroupID {
			t.Errorf("rename landed despite failed duplicate check: %+v", groups)
		}
	}
}
