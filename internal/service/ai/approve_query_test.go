package ai_test

import (
	"strings"
	"testing"
)

// findTag answers "does this term exist in this category" with one filtered
// lookup, not by pulling every tag of the category into memory.
func TestApproveLooksUpTagWithFilteredQuery(t *testing.T) {
	setupTestDB(t)
	captureLogs(t)

	f := seedFile(t, "clothes/hat.jpg")
	if _, err := newCategorySvc().AddCategory("服饰", ""); err != nil {
		t.Fatalf("seed category: %v", err)
	}
	id := seedSuggestion(t, f.FileID, "服饰", "帽子", "")

	sqls := fileSelects(t, "tags")
	if _, _, err := newAISvc().Approve([]uint{id}); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if len(*sqls) == 0 {
		t.Fatal("no tags query observed")
	}
	for _, sql := range *sqls {
		if strings.Contains(sql, "count(") {
			t.Errorf("single-row tag lookup paginated the table: %s", sql)
		}
	}
}
