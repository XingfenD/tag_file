package ai

import (
	"testing"

	repoAI "github.com/XingfenD/tag_file/internal/repository/ai"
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
)

// TestNewServiceStoresInjectedDeps pins that NewService keeps the exact
// instances it is handed instead of constructing its own — the whole point of
// injection: no second service graph, no split in-memory state.
func TestNewServiceStoresInjectedDeps(t *testing.T) {
	db := testdb.New(t)

	aiRepo := repoAI.NewRepository(db)
	fileS := fileSvc.NewService(
		repoFile.NewRepository(db),
		repoTag.NewRepository(db),
		repoCategory.NewRepository(db),
		repoConfig.NewRepository(db),
		repoTagGroup.NewRepository(db),
		"",
		"",
	)
	tagS := tagSvc.NewService(repoTag.NewRepository(db), repoCategory.NewRepository(db))
	categoryS := categorySvc.NewService(repoCategory.NewRepository(db), repoTag.NewRepository(db))
	configS := configSvc.NewService(repoConfig.NewRepository(db))

	s := NewService(aiRepo, fileS, tagS, categoryS, configS)

	if s.aiRepo != aiRepo {
		t.Error("aiRepo not the injected instance")
	}
	if s.fileSvc != fileS {
		t.Error("fileSvc not the injected instance")
	}
	if s.tagSvc != tagS {
		t.Error("tagSvc not the injected instance")
	}
	if s.categorySvc != categoryS {
		t.Error("categorySvc not the injected instance")
	}
	if s.configSvc != configS {
		t.Error("configSvc not the injected instance")
	}
	// Test seams (see the Service struct doc): the real extractor is set, the
	// two clients stay nil so the recognition/refine paths build per task.
	if s.Extractor == nil {
		t.Error("Extractor should be the real FFmpegExtractor")
	}
	if s.Client != nil || s.RefineClient != nil {
		t.Error("Client/RefineClient must stay nil for the test seam")
	}
	if s.w.wake == nil {
		t.Error("wake channel must exist from construction so an enqueue can poke it")
	}
}
