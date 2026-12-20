package ai

import (
	"fmt"
	"testing"

	repoCategory "github.com/XingfenD/tag_file/internal/repository/category"
	repoTag "github.com/XingfenD/tag_file/internal/repository/tag"
	categorySvc "github.com/XingfenD/tag_file/internal/service/category"
	tagSvc "github.com/XingfenD/tag_file/internal/service/tag"
	"github.com/XingfenD/tag_file/internal/testdb"
)

// loadTagLibrary only needs id, name and category name; it must not pay for the
// recursive path CTE or load tag descriptions.
func TestLoadTagLibraryQueryCount(t *testing.T) {
	db := testdb.New(t)
	categoryRepo := repoCategory.NewRepository(db)
	tags := tagSvc.NewService(repoTag.NewRepository(db))
	catSvc := categorySvc.NewService(categoryRepo)
	cat, err := catSvc.AddCategory("库", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tags.AddTag(cat.CategoryID, "猫", "", 0); err != nil {
		t.Fatal(err)
	}
	svc := &Service{tagSvc: tags}

	counter := testdb.WatchQueries(t, db)
	if _, err := svc.loadTagLibrary(); err != nil {
		t.Fatalf("loadTagLibrary: %v", err)
	}
	if got := counter.Count(); got != 1 {
		t.Errorf("loadTagLibrary queries = %d, want 1", got)
	}
}

func BenchmarkLoadTagLibrary(b *testing.B) {
	for _, n := range []int{100, 1_000, 10_000, 100_000} {
		b.Run(fmt.Sprintf("n=%d", n), func(b *testing.B) {
			db := testdb.New(b)
			testdb.SeedTagForest(b, db, n)
			svc := &Service{tagSvc: tagSvc.NewService(repoTag.NewRepository(db))}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := svc.loadTagLibrary(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
