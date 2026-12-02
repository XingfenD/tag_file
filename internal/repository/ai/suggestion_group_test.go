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

func suggestionIDs(items []model.AISuggestion) []uint {
	ids := make([]uint, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.SuggestionID)
	}
	return ids
}

func TestListSuggestionFileSummariesOrdersFiles(t *testing.T) {
	repo := repoAI.NewRepository(testdb.New(t))
	seedGroupedSuggestions(t, repo)

	// pending 文件按各自最早建议排序：文件 1（建议 1）、文件 2（建议 2）、文件 3（建议 5）。
	rows, err := repo.ListSuggestionFileSummaries("pending", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	want := []repoAI.SuggestionFileSummary{{FileID: 1, Count: 2}, {FileID: 2, Count: 1}, {FileID: 3, Count: 2}}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("summaries = %v, want %v", rows, want)
	}

	rows, err = repo.ListSuggestionFileSummaries("pending", 0, "reuse")
	if err != nil {
		t.Fatal(err)
	}
	want = []repoAI.SuggestionFileSummary{{FileID: 1, Count: 1}, {FileID: 3, Count: 1}}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("reuse summaries = %v, want %v", rows, want)
	}

	rows, err = repo.ListSuggestionFileSummaries("pending", 2, "")
	if err != nil {
		t.Fatal(err)
	}
	want = []repoAI.SuggestionFileSummary{{FileID: 2, Count: 1}}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("file filter summaries = %v, want %v", rows, want)
	}
}

func TestListSuggestionsByFileIDsFiltersAndOrders(t *testing.T) {
	repo := repoAI.NewRepository(testdb.New(t))
	seedGroupedSuggestions(t, repo)

	items, err := repo.ListSuggestionsByFileIDs("pending", "", []uint{1, 3})
	if err != nil {
		t.Fatal(err)
	}
	if got := suggestionIDs(items); !reflect.DeepEqual(got, []uint{1, 3, 5, 6}) {
		t.Fatalf("suggestions = %v, want [1 3 5 6]", got)
	}

	items, err = repo.ListSuggestionsByFileIDs("pending", "reuse", []uint{1, 3})
	if err != nil {
		t.Fatal(err)
	}
	if got := suggestionIDs(items); !reflect.DeepEqual(got, []uint{1, 5}) {
		t.Fatalf("reuse suggestions = %v, want [1 5]", got)
	}

	items, err = repo.ListSuggestionsByFileIDs("pending", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Fatalf("empty file list = %v, want no rows", items)
	}
}

func TestCountPendingByFiles(t *testing.T) {
	repo := repoAI.NewRepository(testdb.New(t))
	seedGroupedSuggestions(t, repo)

	empty, err := repo.CountPendingByFiles(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(empty) != 0 {
		t.Fatalf("empty input = %v, want empty map", empty)
	}

	got, err := repo.CountPendingByFiles([]uint{1, 3})
	if err != nil {
		t.Fatal(err)
	}
	want := map[uint]int64{1: 2, 3: 2}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("counts = %v, want %v", got, want)
	}
}
