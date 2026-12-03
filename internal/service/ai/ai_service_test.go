package ai_test

import (
	"mime"
	"path/filepath"
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	repoAI "github.com/XingfenD/tag_file/internal/repository/ai"
	repoCategory "github.com/XingfenD/tag_file/internal/repository/category"
	repoConfig "github.com/XingfenD/tag_file/internal/repository/config"
	repoFile "github.com/XingfenD/tag_file/internal/repository/file"
	repoTag "github.com/XingfenD/tag_file/internal/repository/tag"
	repoTagGroup "github.com/XingfenD/tag_file/internal/repository/taggroup"
	"github.com/XingfenD/tag_file/internal/service/ai"
	categorySvc "github.com/XingfenD/tag_file/internal/service/category"
	configSvc "github.com/XingfenD/tag_file/internal/service/config"
	fileSvc "github.com/XingfenD/tag_file/internal/service/file"
	tagSvc "github.com/XingfenD/tag_file/internal/service/tag"
	"github.com/XingfenD/tag_file/internal/testdb"
	"github.com/XingfenD/tag_file/pkg/configschema"
	"gorm.io/gorm"
)

// testDB is the database of the most recent setupTestDB. These tests never run
// in parallel, so helpers that only carry *testing.T can reach the live handle
// through it instead of threading a second parameter through every call.
var testDB *gorm.DB

func setupTestDB(t *testing.T) {
	t.Helper()
	testDB = testdb.New(t)
}

func newConfigSvc() *configSvc.Service {
	return configSvc.NewService(repoConfig.NewRepository(testDB), configschema.NewRegistry(ai.ConfigBlock()))
}

func newCategorySvc() *categorySvc.Service {
	return categorySvc.NewService(repoCategory.NewRepository(testDB))
}

func newTagSvc() *tagSvc.Service {
	return tagSvc.NewService(repoTag.NewRepository(testDB), repoCategory.NewRepository(testDB))
}

func newFileSvc() *fileSvc.Service {
	return fileSvc.NewService(
		repoFile.NewRepository(testDB),
		repoTag.NewRepository(testDB),
		repoConfig.NewRepository(testDB),
		repoTagGroup.NewRepository(testDB),
		"",
		"",
	)
}

// newAISvc builds a full fresh ai graph, the way each no-arg constructor used
// to build its own dependencies.
func newAISvc() *ai.Service {
	return ai.NewService(repoAI.NewRepository(testDB), newFileSvc(), newTagSvc(), newCategorySvc(), newConfigSvc())
}

func seedFile(t *testing.T, path string) *model.File {
	t.Helper()
	f, err := repoFile.NewRepository(testDB).Create().
		SetPath(path).
		SetName(filepath.Base(path)).
		SetType(mime.TypeByExtension(filepath.Ext(path))).
		Exec()
	if err != nil {
		t.Fatalf("seed file: %v", err)
	}
	return f
}

func TestAIModels_Migrate(t *testing.T) {
	setupTestDB(t)
	m := testDB.Migrator()
	if !m.HasTable(&model.AITask{}) || !m.HasTable(&model.AISuggestion{}) {
		t.Fatal("expected ai_tasks and ai_suggestions tables")
	}
}
