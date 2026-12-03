package category_test

import (
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	repoCategory "github.com/XingfenD/tag_file/internal/repository/category"
	"github.com/XingfenD/tag_file/internal/testdb"
)

func TestFindByName_IsExact(t *testing.T) {
	db := testdb.New(t)
	for _, name := range []string{"类型", "类型二"} {
		if err := db.Create(&model.TagCategory{CategoryName: name}).Error; err != nil {
			t.Fatal(err)
		}
	}
	repo := repoCategory.NewRepository(db)

	got, err := repo.Find().ByName("类型").Exec()
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	if got == nil || got.CategoryName != "类型" {
		t.Errorf("ByName(类型) = %+v, want the exact row", got)
	}

	missing, err := repo.Find().ByName("类").Exec()
	if err != nil {
		t.Fatalf("Find missing: %v", err)
	}
	if missing != nil {
		t.Errorf("ByName(类) = %+v, want nil (no substring match)", missing)
	}
}

func TestSearch_TotalIgnoresPaging(t *testing.T) {
	db := testdb.New(t)
	for _, name := range []string{"类型一", "类型二", "别的"} {
		if err := db.Create(&model.TagCategory{CategoryName: name}).Error; err != nil {
			t.Fatal(err)
		}
	}
	repo := repoCategory.NewRepository(db)

	rows, total, err := repo.Search().ByName("类型").Offset(0).Limit(1).Exec()
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(rows) != 1 {
		t.Errorf("rows = %d, want 1 (limit)", len(rows))
	}
	if total != 2 {
		t.Errorf("total = %d, want 2 (all matches, not the page)", total)
	}

	second, _, err := repo.Search().ByName("类型").Offset(1).Limit(1).Exec()
	if err != nil {
		t.Fatalf("Search page 2: %v", err)
	}
	if len(second) != 1 || second[0].CategoryID == rows[0].CategoryID {
		t.Errorf("page 2 = %+v, want the other match", second)
	}
}

func TestFind_WithoutSelectorReturnsError(t *testing.T) {
	repo := repoCategory.NewRepository(testdb.New(t))

	if _, err := repo.Find().Exec(); err == nil {
		t.Fatal("Find().Exec() with no selector must return an error, not panic")
	}
}

func TestDelete_WithoutIDReturnsError(t *testing.T) {
	repo := repoCategory.NewRepository(testdb.New(t))

	if err := repo.Delete().Exec(); err == nil {
		t.Fatal("Delete().Exec() without ByID must return an error, not panic")
	}
}
