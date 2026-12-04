package file_test

import (
	"path"
	"path/filepath"
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/model"
	repoFile "github.com/XingfenD/tag_file/internal/repository/file"
	"github.com/XingfenD/tag_file/internal/service/file"
	"github.com/XingfenD/tag_file/internal/testdb"
	"github.com/XingfenD/tag_file/pkg/mediamime"
)

// seedFile writes a file row directly so the tag counter and done flag can be
// set to exact values without going through scan.
func seedFile(t *testing.T, path string, tagCnt int, done bool) *model.File {
	t.Helper()
	f := &model.File{
		FilePath: path,
		FileName: filepath.Base(path),
		FileSize: 1,
		FileType: "text/plain",
		TagCnt:   tagCnt,
		TagDone:  done,
	}
	if err := graphOf(t).db.Create(f).Error; err != nil {
		t.Fatal(err)
	}
	return f
}

func TestRandomFile_DefaultScopeSkipsDone(t *testing.T) {
	setupWorkspace(t)
	svc := workspaceSvc(t)
	seedFile(t, "done.txt", 2, true)
	want := seedFile(t, "todo.txt", 0, false)

	for i := 0; i < 20; i++ {
		pick, err := svc.RandomFile("", nil)
		if err != nil {
			t.Fatalf("RandomFile: %v", err)
		}
		if pick == nil || pick.File.FileID != want.FileID {
			t.Fatalf("draw %d: got %v, want only todo.txt", i, pick)
		}
		if pick.Total != 1 || pick.Remaining != 1 {
			t.Fatalf("pool: got total=%d remaining=%d, want 1/1", pick.Total, pick.Remaining)
		}
	}
}

func TestRandomFile_UntaggedScopeSkipsTagged(t *testing.T) {
	setupWorkspace(t)
	svc := workspaceSvc(t)
	seedFile(t, "tagged.txt", 3, false)
	want := seedFile(t, "bare.txt", 0, false)

	for i := 0; i < 10; i++ {
		pick, err := svc.RandomFile(file.ScopeUntagged, nil)
		if err != nil {
			t.Fatalf("RandomFile: %v", err)
		}
		if pick == nil || pick.File.FileID != want.FileID {
			t.Fatalf("draw %d: got %v, want only bare.txt", i, pick)
		}
	}
}

func TestRandomFile_ExcludeShrinksPool(t *testing.T) {
	setupWorkspace(t)
	svc := workspaceSvc(t)
	a := seedFile(t, "a.txt", 0, false)
	b := seedFile(t, "b.txt", 0, false)
	c := seedFile(t, "c.txt", 0, false)

	pick, err := svc.RandomFile(file.ScopeAll, []uint{a.FileID, b.FileID})
	if err != nil {
		t.Fatalf("RandomFile: %v", err)
	}
	if pick == nil || pick.File.FileID != c.FileID {
		t.Fatalf("got %v, want only c.txt", pick)
	}
	if pick.Total != 3 || pick.Remaining != 1 {
		t.Fatalf("pool: got total=%d remaining=%d, want 3/1", pick.Total, pick.Remaining)
	}
}

func TestRandomFile_ExhaustedRedrawsFromScope(t *testing.T) {
	setupWorkspace(t)
	svc := workspaceSvc(t)
	a := seedFile(t, "a.txt", 0, false)
	b := seedFile(t, "b.txt", 0, false)

	pick, err := svc.RandomFile(file.ScopeAll, []uint{a.FileID, b.FileID})
	if err != nil {
		t.Fatalf("RandomFile: %v", err)
	}
	if pick == nil {
		t.Fatal("expected a redraw, got nil pick")
	}
	if !pick.Exhausted {
		t.Error("Exhausted = false, want true when every candidate was shown")
	}
	if pick.File.FileID != a.FileID && pick.File.FileID != b.FileID {
		t.Errorf("redraw picked an unexpected file: %s", pick.File.FilePath)
	}
	if pick.Total != 2 || pick.Remaining != 0 {
		t.Errorf("pool: got total=%d remaining=%d, want 2/0", pick.Total, pick.Remaining)
	}
}

func TestRandomFile_EmptyScopeReturnsNil(t *testing.T) {
	setupWorkspace(t)
	svc := workspaceSvc(t)
	seedFile(t, "done.txt", 1, true)

	pick, err := svc.RandomFile(file.ScopeTodo, nil)
	if err != nil {
		t.Fatalf("RandomFile: %v", err)
	}
	if pick != nil {
		t.Errorf("got %v, want nil pick for a scope with no files", pick)
	}
}

func TestRandomFile_InvalidScopeErrors(t *testing.T) {
	setupWorkspace(t)
	if _, err := workspaceSvc(t).RandomFile("nonsense", nil); err == nil {
		t.Error("expected an error for an unknown scope")
	}
}

// Guards against ORDER BY silently degrading to a fixed row order: with three
// candidates and no exclusions, 40 draws must hit all of them. Missing one
// candidate has probability (2/3)^40 ≈ 9e-8, far below any plausible flake rate.
func TestRandomFile_DrawsVary(t *testing.T) {
	setupWorkspace(t)
	svc := workspaceSvc(t)
	seedFile(t, "a.txt", 0, false)
	seedFile(t, "b.txt", 0, false)
	seedFile(t, "c.txt", 0, false)

	seen := make(map[uint]bool)
	for i := 0; i < 40; i++ {
		pick, err := svc.RandomFile(file.ScopeAll, nil)
		if err != nil {
			t.Fatalf("draw %d: %v", i, err)
		}
		if pick == nil {
			t.Fatalf("draw %d: nil pick", i)
		}
		seen[pick.File.FileID] = true
	}
	if len(seen) != 3 {
		t.Errorf("40 draws saw %d of 3 files, want all 3", len(seen))
	}
}

// 启动修复把裸扩展名类型（如 MIME 表不可用时 mime.TypeByExtension 落空留下的）
// 重算成规范 MIME 型；已经是 MIME 型的、以及兜底表外合法的裸扩展名（如 .md）
// 一律不动。
func TestRepairFileTypesBackfillsBareExtensions(t *testing.T) {
	db := testdb.New(t)
	a := app.New(db)
	repo := repoFile.NewRepository(db)
	seed := []struct{ path, typ string }{
		{"vid/clip.mp4", ".mp4"},
		{"vid/clip.mov", ".mov"},
		{"pic/photo.jpg", "image/jpeg"},
		{"doc/readme.md", ".md"},
		{"doc/notes.tagfileunknownext", ".tagfileunknownext"},
	}
	for _, s := range seed {
		if _, err := repo.Create().SetPath(s.path).SetName(path.Base(s.path)).SetType(s.typ).Exec(); err != nil {
			t.Fatalf("seed %s: %v", s.path, err)
		}
	}

	if err := a.File.RepairFileTypes(); err != nil {
		t.Fatalf("repair: %v", err)
	}

	want := map[string]string{
		"vid/clip.mp4":                "video/mp4",
		"vid/clip.mov":                "video/quicktime",
		"pic/photo.jpg":               "image/jpeg",
		"doc/readme.md":               mediamime.TypeByExtension("doc/readme.md"),
		"doc/notes.tagfileunknownext": ".tagfileunknownext",
	}
	for path, typ := range want {
		f, err := repo.Find().ByPath(path).Exec()
		if err != nil || f == nil {
			t.Fatalf("find %s: %v", path, err)
		}
		if f.FileType != typ {
			t.Errorf("file_type for %s = %q, want %q", path, f.FileType, typ)
		}
	}

	var marker int64
	if err := db.Model(&model.DataMigration{}).Where("id = ?", "file_type_mime_repair_v1").Count(&marker).Error; err != nil {
		t.Fatalf("count marker: %v", err)
	}
	if marker != 1 {
		t.Errorf("data_migrations rows = %d, want 1", marker)
	}

	// 幂等且已标记：第二次启动直接短路，跳过 files 表扫描。
	// 新插入的裸扩展名行保持原样，证明没有回到全表扫描。
	if _, err := repo.Create().SetPath("vid/late.mp4").SetName("late.mp4").SetType(".mp4").Exec(); err != nil {
		t.Fatalf("seed late file: %v", err)
	}
	if err := a.File.RepairFileTypes(); err != nil {
		t.Fatalf("second repair: %v", err)
	}
	late, err := repo.Find().ByPath("vid/late.mp4").Exec()
	if err != nil || late == nil {
		t.Fatalf("find late file: %v", err)
	}
	if late.FileType != ".mp4" {
		t.Errorf("late file_type = %q, want %q (marker must short-circuit the scan)", late.FileType, ".mp4")
	}
}

// A NULL file_type never satisfies "NOT LIKE", so the repair scan must include
// it explicitly; otherwise the marker is recorded while the row stays NULL.
func TestRepairFileTypesRewritesNullType(t *testing.T) {
	db := testdb.New(t)
	a := app.New(db)
	repo := repoFile.NewRepository(db)

	if err := db.Table("files").Create(map[string]any{
		"file_path": "vid/legacy.mp4",
		"file_name": "legacy.mp4",
		"file_size": int64(1),
		"file_type": nil,
	}).Error; err != nil {
		t.Fatalf("seed null type: %v", err)
	}

	if err := a.File.RepairFileTypes(); err != nil {
		t.Fatalf("repair: %v", err)
	}

	file, err := repo.Find().ByPath("vid/legacy.mp4").Exec()
	if err != nil || file == nil {
		t.Fatalf("find repaired file: %v", err)
	}
	if file.FileType != "video/mp4" {
		t.Errorf("file_type = %q, want video/mp4", file.FileType)
	}
}

func leaf(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' {
			return p[i+1:]
		}
	}
	return p
}
