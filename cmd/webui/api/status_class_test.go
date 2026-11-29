package api

import (
	"net/url"
	"testing"
)

// Client mistakes and missing resources keep their status: only an unexpected
// failure is a 500.
func TestServiceFailuresUseTheirOwnStatusClass(t *testing.T) {
	r := newTestEngine(t)
	seedFixture(t, "a.txt")

	cases := []struct {
		name   string
		method string
		target string
		body   string
		want   int
	}{
		{"rename with a separator", "PUT", "/api/files/rename",
			"file_path=a.txt&new_name=sub%2Fb.txt", 400},
		{"tag an unregistered file", "POST", "/api/files/tag",
			"file_path=missing.txt&tag_id=1", 404},
		{"mark an unregistered file done", "POST", "/api/files/done",
			"file_path=missing.txt&done=true", 404},
		{"import a directory", "POST", "/api/files/import",
			"path=" + url.QueryEscape(t.TempDir()), 400},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, out := doRequest(t, r, tc.method, tc.target, tc.body)
			if code != tc.want {
				t.Fatalf("got %d %v, want %d", code, out, tc.want)
			}
			if out["ok"] != false {
				t.Fatalf("envelope ok = %v, want false", out["ok"])
			}
		})
	}
}
