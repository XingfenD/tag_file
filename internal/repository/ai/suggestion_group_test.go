package ai_test

import (
	"reflect"
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	repoAI "github.com/XingfenD/tag_file/internal/repository/ai"
	"github.com/XingfenD/tag_file/internal/testdb"
)

func seedGroupedSuggestions(t *testing.T, repo *repoAI.Repository) {
	t.Helper()
	matched := uint(10)
	items := []model.AISuggestion{
		{FileID: 1, TaskID: 1, CategoryName: "c", TagName: "f1a", MatchedTagID: &matched, ReviewStatus: "pending"},
		{FileID: 2, TaskID: 1, CategoryName: "c", TagName: "f2a", ReviewStatus: "pending"},
		{FileID: 1, TaskID: 1, CategoryName: "c", TagName: "f1b", ReviewStatus: "pending"},
		{FileID: 3, TaskID: 1, CategoryName: "c", TagName: "f3a", MatchedTagID: &matched, ReviewStatus: "approved"},
		{FileID: 3, TaskID: 1, CategoryName: "c", TagName: "f3b", MatchedTagID: &matched, ReviewStatus: "pending"},
		{FileID: 3, TaskID: 1, CategoryName: "c", TagName: "f3c", ReviewStatus: "pending"},
	}
	if err := repo.CreateSuggestions(items); err != nil {
		t.Fatal(err)
	}
}

func TestListSuggestionFileIDsPagesByFile(t *testing.T) {
	repo := repoAI.NewRepository(testdb.New(t))
	seedGroupedSuggestions(t, repo)

	// pending 文件按各自最早建议排序：文件 1（建议 1）、文件 2（建议 2）、文件 3（建议 5）。
	ids, total, err := repo.ListSuggestionFileIDs("pending", 0, "", 0, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ids, []uint{1, 2}) || total != 3 {
		t.Fatalf("page 1 = %v total %d, want [1 2] total 3", ids, total)
	}

	ids, _, err = repo.ListSuggestionFileIDs("pending", 0, "", 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ids, []uint{3}) {
		t.Fatalf("page 2 ids = %v, want [3]", ids)
	}

	ids, total, err = repo.ListSuggestionFileIDs("pending", 2, "", 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ids, []uint{2}) || total != 1 {
		t.Fatalf("file filter = %v total %d, want [2] total 1", ids, total)
	}

	ids, total, err = repo.ListSuggestionFileIDs("approved", 0, "", 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ids, []uint{3}) || total != 1 {
		t.Fatalf("approved = %v total %d, want [3] total 1", ids, total)
	}
}

func TestListSuggestionFileIDsFiltersByMatch(t *testing.T) {
	repo := repoAI.NewRepository(testdb.New(t))
	seedGroupedSuggestions(t, repo)

	ids, total, err := repo.ListSuggestionFileIDs("pending", 0, "reuse", 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ids, []uint{1, 3}) || total != 2 {
		t.Fatalf("reuse = %v total %d, want [1 3] total 2", ids, total)
	}

	// 新词文件按最早的新词建议排序：文件 2（建议 2）、文件 1（建议 3）、文件 3（建议 6）。
	ids, total, err = repo.ListSuggestionFileIDs("pending", 0, "new", 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ids, []uint{2, 1, 3}) || total != 3 {
		t.Fatalf("new = %v total %d, want [2 1 3] total 3", ids, total)
	}
}

func TestListSuggestionsByFileIDsFiltersAndOrders(t *testing.T) {
	repo := repoAI.NewRepository(testdb.New(t))
	seedGroupedSuggestions(t, repo)

	items, total, err := repo.ListSuggestions().ByStatus("pending").ByFileIDs([]uint{1, 3}).Exec()
	if err != nil {
		t.Fatal(err)
	}
	got := make([]uint, 0, len(items))
	for _, item := range items {
		got = append(got, item.SuggestionID)
	}
	if !reflect.DeepEqual(got, []uint{1, 3, 5, 6}) || total != 4 {
		t.Fatalf("suggestions = %v total %d, want [1 3 5 6] total 4", got, total)
	}

	items, total, err = repo.ListSuggestions().ByStatus("pending").ByMatch("reuse").ByFileIDs([]uint{1, 3}).Exec()
	if err != nil {
		t.Fatal(err)
	}
	got = got[:0]
	for _, item := range items {
		got = append(got, item.SuggestionID)
	}
	if !reflect.DeepEqual(got, []uint{1, 5}) || total != 2 {
		t.Fatalf("reuse suggestions = %v total %d, want [1 5] total 2", got, total)
	}
}
