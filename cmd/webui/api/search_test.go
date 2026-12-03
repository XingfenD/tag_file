package api

import (
	"net/url"
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
)

// TestHandleSearchReturnsTagDone pins the file DTO's完成标记: the search list is
// rendered by the same row component as other file lists, which reads tag_done
// to draw the status dot.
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
