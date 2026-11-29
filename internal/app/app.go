// Package app is the composition root: it builds every repository and service
// exactly once from a single *gorm.DB and wires the dependency graph, so both
// the CLI and the WebUI run against one shared set of instances. Nothing here
// reads the pkg/storage global — the caller hands in the handle.
package app

import (
	"log"

	"github.com/XingfenD/tag_file/internal/service/ai"
	categorySvc "github.com/XingfenD/tag_file/internal/service/category"
	configSvc "github.com/XingfenD/tag_file/internal/service/config"
	exportSvc "github.com/XingfenD/tag_file/internal/service/export"
	fileSvc "github.com/XingfenD/tag_file/internal/service/file"
	searchSvc "github.com/XingfenD/tag_file/internal/service/search"
	tagSvc "github.com/XingfenD/tag_file/internal/service/tag"
	taggroupSvc "github.com/XingfenD/tag_file/internal/service/taggroup"

	repoAI "github.com/XingfenD/tag_file/internal/repository/ai"
	repoCategory "github.com/XingfenD/tag_file/internal/repository/category"
	repoConfig "github.com/XingfenD/tag_file/internal/repository/config"
	repoFile "github.com/XingfenD/tag_file/internal/repository/file"
	repoTag "github.com/XingfenD/tag_file/internal/repository/tag"
	repoTagGroup "github.com/XingfenD/tag_file/internal/repository/taggroup"
	"gorm.io/gorm"
)

type App struct {
	DB       *gorm.DB
	Category *categorySvc.Service
	Tag      *tagSvc.Service
	Config   *configSvc.Service
	File     *fileSvc.Service
	TagGroup *taggroupSvc.Service
	Search   *searchSvc.Service
	Export   *exportSvc.Service
	AI       *ai.Service

	// Repositories are exposed so callers that need raw data access (the CLI
	// file-type helpers, test seeding/assertions) share the exact same handle
	// the services use — no second connection, no divergent state.
	AIRepo       *repoAI.Repository
	CategoryRepo *repoCategory.Repository
	ConfigRepo   *repoConfig.Repository
	FileRepo     *repoFile.Repository
	TagRepo      *repoTag.Repository
	TagGroupRepo *repoTagGroup.Repository
}

func New(db *gorm.DB) *App {
	categoryRepo := repoCategory.NewRepository(db)
	tagRepo := repoTag.NewRepository(db)
	configRepo := repoConfig.NewRepository(db)
	fileRepo := repoFile.NewRepository(db)
	tagGroupRepo := repoTagGroup.NewRepository(db)
	aiRepo := repoAI.NewRepository(db)

	configS := configSvc.NewService(configRepo)
	categoryS := categorySvc.NewService(categoryRepo, tagRepo)
	tagS := tagSvc.NewService(tagRepo, categoryRepo)
	fileS := fileSvc.NewService(fileRepo, tagRepo, categoryRepo, configRepo, tagGroupRepo)
	taggroupS := taggroupSvc.NewService(tagGroupRepo, tagRepo, fileRepo)
	searchS := searchSvc.NewService(tagRepo, tagGroupRepo, db)
	exportS := exportSvc.NewService(db)
	aiS := ai.NewService(aiRepo, fileS, tagS, categoryS, configS)

	return &App{
		DB:       db,
		Category: categoryS,
		Tag:      tagS,
		Config:   configS,
		File:     fileS,
		TagGroup: taggroupS,
		Search:   searchS,
		Export:   exportS,
		AI:       aiS,

		AIRepo:       aiRepo,
		CategoryRepo: categoryRepo,
		ConfigRepo:   configRepo,
		FileRepo:     fileRepo,
		TagRepo:      tagRepo,
		TagGroupRepo: tagGroupRepo,
	}
}

// Boot runs the best-effort startup hooks over an already-migrated database:
// the frame-interval data migration, config default seeding, and stored
// file-type repair. Each failure is logged and startup continues — none of
// them can leave the database in a state worth refusing to serve over.
func (a *App) Boot(ledgerPath string) {
	if err := ai.MigrateFrameIntervalStorage(a.DB, ledgerPath); err != nil {
		log.Printf("[app] config migration failed, continuing startup: %v", err)
	}
	if err := a.Config.SeedDefaults(); err != nil {
		log.Printf("[app] seed defaults failed, continuing startup: %v", err)
	}
	if err := fileSvc.RepairFileTypes(a.DB); err != nil {
		log.Printf("[app] file-type repair failed, continuing startup: %v", err)
	}
}
