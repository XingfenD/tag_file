package file_test

import (
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/model"
	repoFile "github.com/XingfenD/tag_file/internal/repository/file"
	"github.com/XingfenD/tag_file/internal/service/file"
	"github.com/XingfenD/tag_file/internal/testdb"
	"github.com/XingfenD/tag_file/pkg/mediamime"
)

// 存量修复门：MIME 表不可用时扫入的裸扩展名类型（如 musl 容器没有 /etc/mime.types
// 使 mime.TypeByExtension 落空）必须在启动时被重算成规范 MIME 型；
// 已经是 MIME 型的、以及兜底表外合法的裸扩展名（如 .md）一律不许碰。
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
		if _, err := repo.Create().SetPath(s.path).SetName(leaf(s.path)).SetType(s.typ).Exec(); err != nil {
			t.Fatalf("seed %s: %v", s.path, err)
		}
	}

	if err := file.RepairFileTypes(a.DB); err != nil {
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
	if err := file.RepairFileTypes(a.DB); err != nil {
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

func leaf(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' {
			return p[i+1:]
		}
	}
	return p
}
