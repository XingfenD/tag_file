package api

import (
	"net/url"
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
)

// TestHandleSearchReturnsTagDone pins that the search response carries the
// file's completion flag: clients render it without a second detail request.
func TestHandleSearchReturnsTagDone(t *testing.T) {
	r := newTestEngine(t)
	mustCreate(t, testDB, &model.File{
		FilePath: "a.jpg", FileName: "a.jpg", FileSize: 1, FileType: "image/jpeg", TagDone: true,
	})

	query := `{"logic":"and","conditions":[{"type":"filename","op":"contains","value":"a"}]}`
	code, out := doRequest(t, r, "POST", "/api/search", "query="+url.QueryEscape(query))
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}

	results, _ := out["results"].([]any)
	if len(results) != 1 {
		t.Fatalf("results = %v, want one row", out["results"])
	}
	row, _ := results[0].(map[string]any)
	file, _ := row["file"].(map[string]any)
	if file["tag_done"] != true {
		t.Errorf("tag_done = %v, want true", file["tag_done"])
	}
}

// The search page renders tag paths only; the payload must not advertise
// association id/value/category the handler cannot resolve for a search hit.
func TestHandleSearchTagsCarryOnlyPaths(t *testing.T) {
	r := newTestEngine(t)
	seedFixture(t, "a.jpg")

	query := `{"logic":"and","conditions":[{"type":"filename","op":"contains","value":"a"}]}`
	code, out := doRequest(t, r, "POST", "/api/search", "query="+url.QueryEscape(query))
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}

	results, _ := out["results"].([]any)
	row, _ := results[0].(map[string]any)
	tags, _ := row["tags"].([]any)
	if len(tags) != 1 {
		t.Fatalf("tags = %v, want one entry", row["tags"])
	}
	tag, _ := tags[0].(map[string]any)
	if len(tag) != 1 || tag["tag_path"] != "tmp" {
		t.Errorf("tag = %v, want only {tag_path: \"tmp\"}", tag)
	}
}
