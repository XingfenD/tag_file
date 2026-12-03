package api

import (
	"fmt"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	aiSvc "github.com/XingfenD/tag_file/internal/service/ai"
)

func seedSuggestionFile(t *testing.T, path string) model.File {
	t.Helper()
	f := model.File{FilePath: path, FileName: filepath.Base(path), FileSize: 1, FileType: "image/jpeg"}
	mustCreate(t, testDB, &f)
	return f
}

func seedSuggestion(t *testing.T, fileID, taskID uint, status, tag string) model.AISuggestion {
	t.Helper()
	s := model.AISuggestion{
		TaskID: taskID, FileID: fileID,
		CategoryName: "类型", TagName: tag,
		FinalCategoryName: "类型", FinalTagName: tag,
		ReviewStatus: status,
	}
	mustCreate(t, testDB, &s)
	return s
}

func TestListAISuggestionsGroupsByFile(t *testing.T) {
	r := newTestEngine(t)
	a := seedSuggestionFile(t, "dir/a.jpg")
	b := seedSuggestionFile(t, "dir/b.jpg")
	seedSuggestion(t, a.FileID, 1, "pending", "a1")
	seedSuggestion(t, a.FileID, 1, "approved", "skip")
	seedSuggestion(t, b.FileID, 1, "pending", "b1")
	seedSuggestion(t, b.FileID, 1, "pending", "b2")
	seedSuggestion(t, 999, 1, "pending", "ghost")

	code, out := doRequest(t, r, "GET", "/api/ai/suggestions?group_by=file", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	groups, ok := out["groups"].([]any)
	if !ok || len(groups) != 3 {
		t.Fatalf("groups = %v, want 3 entries", out["groups"])
	}
	first := groups[0].(map[string]any)
	if first["file_id"] != float64(a.FileID) || len(first["suggestions"].([]any)) != 1 {
		t.Fatalf("first group = %v, want file %d with 1 suggestion", first, a.FileID)
	}
	second := groups[1].(map[string]any)
	if second["file_path"] != "dir/b.jpg" || len(second["suggestions"].([]any)) != 2 {
		t.Fatalf("second group = %v, want dir/b.jpg with 2 suggestions", second)
	}
	ghost := groups[2].(map[string]any)
	if ghost["file_path"] != "" {
		t.Fatalf("ghost file_path = %q, want empty", ghost["file_path"])
	}
	pg := out["pagination"].(map[string]any)
	if pg["total"] != float64(4) || pg["page_size"] != float64(10) {
		t.Fatalf("pagination = %v, want total 4 page_size 10", pg)
	}

	// 平铺模式必须保持兼容：items 仍在，groups 不出现。
	_, flat := doRequest(t, r, "GET", "/api/ai/suggestions?status=pending", "")
	if _, grouped := flat["groups"]; grouped {
		t.Fatalf("flat response unexpectedly has groups: %v", flat)
	}
	if items, ok := flat["items"].([]any); !ok || len(items) != 4 {
		t.Fatalf("flat items = %v, want 4 pending rows", flat["items"])
	}

	// 空页也必须是数组，前端才能稳定判断 groups.length。
	_, empty := doRequest(t, r, "GET", "/api/ai/suggestions?group_by=file&status=rejected", "")
	if groups, ok := empty["groups"].([]any); !ok || len(groups) != 0 {
		t.Fatalf("empty groups = %v, want []", empty["groups"])
	}
}

func TestListAISuggestionsFiltersByMatch(t *testing.T) {
	r := newTestEngine(t)
	matched := uint(10)
	c := seedSuggestionFile(t, "dir/c.jpg")
	d := seedSuggestionFile(t, "dir/d.jpg")
	e := seedSuggestionFile(t, "dir/e.jpg")
	mustCreate(t, testDB, &model.AISuggestion{
		TaskID: 1, FileID: c.FileID, CategoryName: "类型", TagName: "c1",
		FinalCategoryName: "类型", FinalTagName: "c1", MatchedTagID: &matched, ReviewStatus: "pending",
	})
	seedSuggestion(t, d.FileID, 1, "pending", "d1")
	mustCreate(t, testDB, &model.AISuggestion{
		TaskID: 1, FileID: e.FileID, CategoryName: "类型", TagName: "e1",
		FinalCategoryName: "类型", FinalTagName: "e1", MatchedTagID: &matched, ReviewStatus: "pending",
	})
	seedSuggestion(t, e.FileID, 1, "pending", "e2")

	assertGroups := func(query string, wantFiles []model.File, wantTotal float64) {
		t.Helper()
		code, out := doRequest(t, r, "GET", "/api/ai/suggestions?group_by=file&"+query, "")
		if code != 200 || out["ok"] != true {
			t.Fatalf("%s: got %d %v", query, code, out)
		}
		groups := out["groups"].([]any)
		if len(groups) != len(wantFiles) {
			t.Fatalf("%s: groups = %v, want %d files", query, groups, len(wantFiles))
		}
		for i, want := range wantFiles {
			got := groups[i].(map[string]any)
			if got["file_id"] != float64(want.FileID) {
				t.Fatalf("%s: group %d file_id = %v, want %d", query, i, got["file_id"], want.FileID)
			}
		}
		pg := out["pagination"].(map[string]any)
		if pg["total"] != wantTotal {
			t.Fatalf("%s: total = %v, want %v", query, pg["total"], wantTotal)
		}
	}

	assertGroups("match=reuse", []model.File{c, e}, 2)
	assertGroups("match=new", []model.File{d, e}, 2)
	assertGroups("match=all", []model.File{c, d, e}, 4)

	code, out := doRequest(t, r, "GET", "/api/ai/suggestions?group_by=file&match=bogus", "")
	if code != 400 || out["ok"] != false {
		t.Fatalf("invalid match: got %d %v, want 400 ok=false", code, out)
	}

	_, flat := doRequest(t, r, "GET", "/api/ai/suggestions?match=reuse", "")
	if items, ok := flat["items"].([]any); !ok || len(items) != 2 {
		t.Fatalf("flat reuse items = %v, want 2 matched rows", flat["items"])
	}
}

func TestListAISuggestionsPagesBySuggestionBudget(t *testing.T) {
	r := newTestEngine(t)
	files := make([]model.File, 0, 11)
	for i := 1; i <= 11; i++ {
		f := seedSuggestionFile(t, fmt.Sprintf("dir/f%02d.jpg", i))
		seedSuggestion(t, f.FileID, 1, "pending", fmt.Sprintf("t%02d", i))
		files = append(files, f)
	}

	_, p1 := doRequest(t, r, "GET", "/api/ai/suggestions?group_by=file&page=1", "")
	groups1 := p1["groups"].([]any)
	pg1 := p1["pagination"].(map[string]any)
	if len(groups1) != 10 || pg1["total"] != float64(11) || pg1["total_pages"] != float64(2) || pg1["has_next"] != true {
		t.Fatalf("page 1 = %d groups, pagination %v; want 10 groups, total 11, 2 pages", len(groups1), pg1)
	}
	for i := 0; i < 10; i++ {
		g := groups1[i].(map[string]any)
		if g["file_id"] != float64(files[i].FileID) {
			t.Fatalf("page 1 group %d file_id = %v, want %d", i, g["file_id"], files[i].FileID)
		}
	}

	_, p2 := doRequest(t, r, "GET", "/api/ai/suggestions?group_by=file&page=2", "")
	groups2 := p2["groups"].([]any)
	pg2 := p2["pagination"].(map[string]any)
	if len(groups2) != 1 || pg2["has_prev"] != true {
		t.Fatalf("page 2 = %d groups, pagination %v; want 1 group with prev", len(groups2), pg2)
	}
	last := groups2[0].(map[string]any)
	if last["file_id"] != float64(files[10].FileID) {
		t.Fatalf("page 2 file_id = %v, want %d", last["file_id"], files[10].FileID)
	}
}

func TestListAISuggestionsKeepsFilesWhole(t *testing.T) {
	r := newTestEngine(t)
	files := make([]model.File, 0, 4)
	for _, tc := range []struct {
		path string
		n    int
	}{
		{"dir/a-six.jpg", 6},
		{"dir/b-six.jpg", 6},
		{"dir/c-twelve.jpg", 12},
		{"dir/d-one.jpg", 1},
	} {
		f := seedSuggestionFile(t, tc.path)
		for i := 0; i < tc.n; i++ {
			seedSuggestion(t, f.FileID, 1, "pending", fmt.Sprintf("s%02d", i))
		}
		files = append(files, f)
	}

	// 6 + 6 不能同页（12 > 10）；12 条的单文件独占一页，D 落到第 4 页。
	wantPerPage := []struct {
		file  model.File
		count int
	}{
		{files[0], 6},
		{files[1], 6},
		{files[2], 12},
		{files[3], 1},
	}
	for i, want := range wantPerPage {
		_, out := doRequest(t, r, "GET", fmt.Sprintf("/api/ai/suggestions?group_by=file&page=%d", i+1), "")
		groups := out["groups"].([]any)
		pg := out["pagination"].(map[string]any)
		if pg["total"] != float64(25) || pg["total_pages"] != float64(4) || pg["page_size"] != float64(10) {
			t.Fatalf("page %d pagination = %v; want total 25, 4 pages, size 10", i+1, pg)
		}
		if len(groups) != 1 {
			t.Fatalf("page %d groups = %d, want 1 whole file", i+1, len(groups))
		}
		g := groups[0].(map[string]any)
		if g["file_id"] != float64(want.file.FileID) || len(g["suggestions"].([]any)) != want.count {
			t.Fatalf("page %d group = file %v with %d suggestions; want file %d with %d",
				i+1, g["file_id"], len(g["suggestions"].([]any)), want.file.FileID, want.count)
		}
	}

	// 越界页夹回最后一页，不返回空组。
	_, out := doRequest(t, r, "GET", "/api/ai/suggestions?group_by=file&page=99", "")
	pg := out["pagination"].(map[string]any)
	groups := out["groups"].([]any)
	if pg["page"] != float64(4) || len(groups) != 1 {
		t.Fatalf("clamped page = %v with %d groups; want page 4 with 1 group", pg["page"], len(groups))
	}
}

func TestPackSuggestionFiles(t *testing.T) {
	file := func(id uint, n int64) aiSvc.SuggestionFileSummary {
		return aiSvc.SuggestionFileSummary{FileID: id, Count: n}
	}
	for _, tc := range []struct {
		name  string
		files []aiSvc.SuggestionFileSummary
		want  [][]uint
	}{
		{
			name:  "files share a page while they fit",
			files: []aiSvc.SuggestionFileSummary{file(1, 3), file(2, 3), file(3, 3)},
			want:  [][]uint{{1, 2, 3}},
		},
		{
			name:  "next file moves whole to the next page",
			files: []aiSvc.SuggestionFileSummary{file(1, 6), file(2, 6), file(3, 5)},
			want:  [][]uint{{1}, {2}, {3}},
		},
		{
			name:  "oversized file gets its own page",
			files: []aiSvc.SuggestionFileSummary{file(1, 6), file(2, 12), file(3, 1)},
			want:  [][]uint{{1}, {2}, {3}},
		},
		{name: "empty", files: nil, want: [][]uint{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pages := aiSvc.PackSuggestionFiles(tc.files, 10)
			got := make([][]uint, 0, len(pages))
			for _, page := range pages {
				ids := make([]uint, 0, len(page))
				for _, f := range page {
					ids = append(ids, f.FileID)
				}
				got = append(got, ids)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("pages = %v, want %v", got, tc.want)
			}
		})
	}
}
