// Package app is the composition root: it builds every repository and service
// exactly once from a single *gorm.DB and wires the dependency graph, so both
// the CLI and the WebUI run against one shared set of instances. The caller
// hands in the handle; no global is read.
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
	"github.com/XingfenD/tag_file/pkg/configschema"

	repoAI "github.com/XingfenD/tag_file/internal/repository/ai"
	repoCategory "github.com/XingfenD/tag_file/internal/repository/category"
	repoConfig "github.com/XingfenD/tag_file/internal/repository/config"
	repoExport "github.com/XingfenD/tag_file/internal/repository/export"
	repoFile "github.com/XingfenD/tag_file/internal/repository/file"
	repoSearch "github.com/XingfenD/tag_file/internal/repository/search"
	repoTag "github.com/XingfenD/tag_file/internal/repository/tag"
	repoTagGroup "github.com/XingfenD/tag_file/internal/repository/taggroup"
	"gorm.io/gorm"
)

type App struct {
	Category *categorySvc.Service
	Tag      *tagSvc.Service
	Config   *configSvc.Service
	File     *fileSvc.Service
	Search   *searchSvc.Service
	Export   *exportSvc.Service
	AI       *ai.Service
	Registry *configschema.Registry
}

// Option overrides one composition-root default.
type Option func(*options)

type options struct {
	workspaceRoot string
	metaDir       string
	schemaBlocks  []configschema.ConfigBlockDescriptor
}

// WithWorkspace makes the graph work against an explicit workspace instead of
// the process working directory: stored paths resolve there, and the scan
// checkpoint lives in metaDir (the .tagfile directory by default).
func WithWorkspace(workspaceRoot, metaDir string) Option {
	return func(o *options) {
		o.workspaceRoot = workspaceRoot
		o.metaDir = metaDir
	}
}

// WithSchemaBlocks adds extra config blocks to the registry built for this App.
// The registry is immutable after New, so blocks must be supplied at
// construction; tests use this to compose fixture blocks with the production ones.
func WithSchemaBlocks(blocks ...configschema.ConfigBlockDescriptor) Option {
	return func(o *options) {
		o.schemaBlocks = append(o.schemaBlocks, blocks...)
	}
}

func New(db *gorm.DB, opts ...Option) *App {
	var o options
	for _, opt := range opts {
		opt(&o)
	}

	categoryRepo := repoCategory.NewRepository(db)
	tagRepo := repoTag.NewRepository(db)
	configRepo := repoConfig.NewRepository(db)
	fileRepo := repoFile.NewRepository(db)
	searchRepo := repoSearch.NewRepository(db)
	tagGroupRepo := repoTagGroup.NewRepository(db)
	aiRepo := repoAI.NewRepository(db)

	blocks := append([]configschema.ConfigBlockDescriptor{fileSvc.ConfigBlock(), ai.ConfigBlock()}, o.schemaBlocks...)
	reg := configschema.NewRegistry(blocks...)

	configS := configSvc.NewService(configRepo, reg)
	categoryS := categorySvc.NewService(categoryRepo)
	tagS := tagSvc.NewService(tagRepo, categoryS)
	// An unresolvable workspace root is a composition failure no caller can
	// recover from (the process cwd is gone or --source cannot be made
	// absolute), so New is the fatal point rather than every service call.
	fileS, fileErr := fileSvc.NewService(fileRepo, tagS, configS, tagGroupRepo, o.workspaceRoot, o.metaDir)
	if fileErr != nil {
		panic(fileErr)
	}
	searchS := searchSvc.NewService(searchRepo, tagS, fileS)
	exportS := exportSvc.NewService(repoExport.NewRepository(db))
	aiS := ai.NewService(aiRepo, fileS, tagS, categoryS, configS)

	return &App{
		Category: categoryS,
		Tag:      tagS,
		Config:   configS,
		File:     fileS,
		Search:   searchS,
		Export:   exportS,
		AI:       aiS,
		Registry: reg,
	}
}

// Boot runs the best-effort startup hooks over an already-migrated database:
// the frame-interval data migration, config default seeding, and stored
// file-type repair. Each failure is logged and startup continues — none of
// them can leave the database in a state worth refusing to serve over.
// ledgerPath is the legacy external ledger, read only to backfill a marker.
func (a *App) Boot(ledgerPath string) {
	if err := ai.MigrateFrameIntervalStorage(a.Config, ledgerPath); err != nil {
		log.Printf("[app] config migration failed, continuing startup: %v", err)
	}
	if err := a.Config.SeedDefaults(); err != nil {
		log.Printf("[app] seed defaults failed, continuing startup: %v", err)
	}
	if err := a.File.RepairFileTypes(); err != nil {
		log.Printf("[app] file-type repair failed, continuing startup: %v", err)
	}
}
