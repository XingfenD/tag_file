package api

import (
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
)

// A failed group query is not an empty group list: the page would silently show
// "no groups" for a file that has them.
func TestFileDetailReportsGroupQueryFailure(t *testing.T) {
	r := newTestEngine(t)
	seedFixture(t, "a.txt")

	if err := testDB.Migrator().DropTable(&model.TagGroup{}); err != nil {
		t.Fatalf("drop tag_groups: %v", err)
	}

	code, out := doRequest(t, r, "GET", "/api/files/detail/a.txt", "")
	if code != 500 || out["ok"] != false {
		t.Fatalf("got %d %v, want 500 ok=false when the group query fails", code, out)
	}
}

// Page parsing is uniform across the API: a malformed page falls back to page 1
// instead of bouncing the client with a 400.
func TestFileDetailClampsInvalidPage(t *testing.T) {
	r := newTestEngine(t)
	seedFixture(t, "a.txt")

	for _, page := range []string{"abc", "0", "-2"} {
		code, out := doRequest(t, r, "GET", "/api/files/detail/a.txt?page="+page, "")
		if code != 200 || out["ok"] != true {
			t.Errorf("page=%s: got %d %v, want 200 ok=true", page, code, out)
			continue
		}
		detail, _ := out["detail"].(map[string]any)
		pg, _ := detail["pagination"].(map[string]any)
		if pg["page"] != float64(1) {
			t.Errorf("page=%s: pagination page=%v, want 1", page, pg["page"])
		}
	}
}

// An unparseable group id must not silently fall back to the first group: the
// response would claim a group the client never asked for.
func TestFileDetailRejectsInvalidGroupID(t *testing.T) {
	r := newTestEngine(t)
	seedFixture(t, "a.txt")

	for _, groupID := range []string{"abc", "0", "-1"} {
		code, out := doRequest(t, r, "GET", "/api/files/detail/a.txt?group_id="+groupID, "")
		if code != 400 || out["ok"] != false {
			t.Errorf("group_id=%s: got %d %v, want 400 ok=false", groupID, code, out)
		}
	}
}
