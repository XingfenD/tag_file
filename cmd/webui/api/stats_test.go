package api

import (
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
)

// The home console asks for one small aggregate instead of pulling the whole
// file tree and counting it in the browser.
func TestStatsReportsConsoleCounts(t *testing.T) {
	r := newTestEngine(t)
	seedFixture(t, "a.txt")
	done := model.File{FilePath: "b.txt", FileName: "b.txt", FileSize: 1, FileType: "text/plain", TagDone: true}
	mustCreate(t, testDB, &done)

	mustCreate(t, testDB, &model.Config{ConfigName: "test_config", ConfigValue: "v"})

	task := model.AITask{FileID: done.FileID, Status: "running"}
	mustCreate(t, testDB, &task)
	mustCreate(t, testDB, &model.AITask{FileID: done.FileID, Status: "done"})
	for _, status := range []string{"pending", "pending", "approved"} {
		mustCreate(t, testDB, &model.AISuggestion{
			TaskID: task.TaskID, FileID: done.FileID,
			CategoryName: "类型", TagName: "t", ReviewStatus: status,
		})
	}

	code, out := doRequest(t, r, "GET", "/api/stats", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	stats, _ := out["stats"].(map[string]any)
	if stats == nil {
		t.Fatalf("no stats object in %v", out)
	}
	want := map[string]float64{
		"files":               2,
		"done_files":          1,
		"categories":          1,
		"tags":                1,
		"configs":             1,
		"pending_suggestions": 2,
		"running_tasks":       1,
	}
	if len(stats) != len(want) {
		t.Errorf("stats has %d fields, want exactly %d: %v", len(stats), len(want), stats)
	}
	for key, value := range want {
		if stats[key] != value {
			t.Errorf("stats[%q] = %v, want %v", key, stats[key], value)
		}
	}
}
