package api

import (
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	aiSvc "github.com/XingfenD/tag_file/internal/service/ai"
)

// The detail payload carries this file's pending proposals only — approved or
// rejected rows and other files' suggestions never leak in — ordered by id,
// with the matched tag path resolved like the review page does.
func TestFileDetailReturnsOnlyPendingSuggestionsOfTheFile(t *testing.T) {
	r := newTestEngine(t)
	fx := seedFixture(t, "dir/a.jpg")
	other := seedSuggestionFile(t, "dir/b.jpg")

	matched := fx.TagID
	first := model.AISuggestion{
		TaskID: 1, FileID: fx.FileID,
		CategoryName: "类型", TagName: "人像", TagValue: "半身",
		FinalCategoryName: "类型", FinalTagName: "人像", FinalValue: "半身",
		MatchedTagID: &matched, ReviewStatus: aiSvc.ReviewPending,
	}
	mustCreate(t, testDB, &first)
	seedSuggestion(t, fx.FileID, 1, aiSvc.ReviewPending, "风景")
	seedSuggestion(t, fx.FileID, 1, aiSvc.ReviewApproved, "已通过")
	seedSuggestion(t, fx.FileID, 1, aiSvc.ReviewRejected, "已拒绝")
	seedSuggestion(t, other.FileID, 1, aiSvc.ReviewPending, "别的文件")

	code, out := doRequest(t, r, "GET", "/api/files/detail/dir/a.jpg", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	detail, ok := out["detail"].(map[string]any)
	if !ok {
		t.Fatalf("detail = %v, want an object", out["detail"])
	}
	items, ok := detail["pending_suggestions"].([]any)
	if !ok || len(items) != 2 {
		t.Fatalf("pending_suggestions = %v, want 2 pending rows", detail["pending_suggestions"])
	}

	head := items[0].(map[string]any)
	if head["suggestion_id"] != float64(first.SuggestionID) {
		t.Errorf("first suggestion_id = %v, want %d (ordered by id)", head["suggestion_id"], first.SuggestionID)
	}
	if head["file_id"] != float64(fx.FileID) || head["file_path"] != "dir/a.jpg" {
		t.Errorf("first file = %v/%v, want %d/dir/a.jpg", head["file_id"], head["file_path"], fx.FileID)
	}
	if head["final_tag_name"] != "人像" || head["final_value"] != "半身" || head["review_status"] != aiSvc.ReviewPending {
		t.Errorf("first suggestion = %v, want 人像/半身/pending", head)
	}
	if head["matched_tag_id"] != float64(fx.TagID) || head["matched_tag_path"] != "tmp" {
		t.Errorf("matched = %v/%v, want %d/tmp", head["matched_tag_id"], head["matched_tag_path"], fx.TagID)
	}

	tail := items[1].(map[string]any)
	if tail["final_tag_name"] != "风景" {
		t.Errorf("second final_tag_name = %v, want 风景", tail["final_tag_name"])
	}
	if tail["matched_tag_path"] != "" {
		t.Errorf("unmatched row path = %v, want empty", tail["matched_tag_path"])
	}
}

// A file without pending proposals answers with an empty array, never null.
func TestFileDetailPendingSuggestionsIsAlwaysAnArray(t *testing.T) {
	r := newTestEngine(t)
	fx := seedFixture(t, "dir/plain.jpg")
	seedSuggestion(t, fx.FileID, 1, aiSvc.ReviewApproved, "已通过")

	code, out := doRequest(t, r, "GET", "/api/files/detail/dir/plain.jpg", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	detail := out["detail"].(map[string]any)
	items, ok := detail["pending_suggestions"].([]any)
	if !ok || len(items) != 0 {
		t.Fatalf("pending_suggestions = %v, want []", detail["pending_suggestions"])
	}
}
