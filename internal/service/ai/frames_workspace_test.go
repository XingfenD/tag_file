package ai

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	repoCategory "github.com/XingfenD/tag_file/internal/repository/category"
	repoConfig "github.com/XingfenD/tag_file/internal/repository/config"
	repoFile "github.com/XingfenD/tag_file/internal/repository/file"
	repoTag "github.com/XingfenD/tag_file/internal/repository/tag"
	repoTagGroup "github.com/XingfenD/tag_file/internal/repository/taggroup"
	categorySvc "github.com/XingfenD/tag_file/internal/service/category"
	configSvc "github.com/XingfenD/tag_file/internal/service/config"
	fileSvc "github.com/XingfenD/tag_file/internal/service/file"
	tagSvc "github.com/XingfenD/tag_file/internal/service/tag"
	"github.com/XingfenD/tag_file/internal/testdb"
	"github.com/XingfenD/tag_file/pkg/configschema"
)

// loadFrames reads the media under the workspace the file service was given,
// not under the process working directory.
func TestLoadFramesResolvesAgainstTheWorkspace(t *testing.T) {
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, "pics"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(ws, "pics", "a.jpg"), []byte("image-bytes"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	t.Chdir(t.TempDir())

	db := testdb.New(t)
	fs, err := fileSvc.NewService(
		repoFile.NewRepository(db),
		tagSvc.NewService(repoTag.NewRepository(db), categorySvc.NewService(repoCategory.NewRepository(db))),
		configSvc.NewService(repoConfig.NewRepository(db), configschema.NewRegistry(ConfigBlock())),
		repoTagGroup.NewRepository(db),
		ws,
		filepath.Join(ws, ".tagfile"),
	)
	if err != nil {
		t.Fatalf("new file service: %v", err)
	}
	s := &Service{fileSvc: fs}

	frames, err := s.loadFrames(context.Background(), &model.File{FilePath: "pics/a.jpg"}, Settings{})
	if err != nil {
		t.Fatalf("loadFrames: %v", err)
	}
	if len(frames) != 1 || string(frames[0]) != "image-bytes" {
		t.Fatalf("frames = %d bytes, want the workspace image", len(frames))
	}
}
