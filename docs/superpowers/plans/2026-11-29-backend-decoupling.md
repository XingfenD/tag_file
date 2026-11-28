# Backend Decoupling Implementation Plan

**Goal:** Remove the global-DB/singleton coupling in `internal/`, split the three responsibilities of `ai.Service`, unify AI provider handling behind one registry, pull tag-path/tag-resolution domain logic out of the presentation layers, and unhook `internal/bootstrap` from the service layer.

**Architecture:** `internal/app` becomes the single composition root: `app.New(db)` wires every repository and service once, and `app.Boot(ledgerPath)` runs the startup hooks that live in their owning services (config seed, ai storage migration, file-type repair). `pkg/storage` keeps the process-level handle only as the entry seam consumed by bootstrap/commands; nothing under `internal/repository` or `internal/service` reads it. Provider behavior (label / required model / client construction) reads from one `providerRegistry` table; AI change broadcasting moves to a generic `internal/eventbus`.

**Tech Stack:** Go 1.25, GORM + glebarez/sqlite, standard `go test`.

**Requirement source:** user audit「后端最值得解耦的 5 处设计」(2026-11-29), verified against HEAD 9967c03 line by line — all five items confirmed, plus: `search.Service` and `export.Service` also read `storage.GetDB()` directly (5 + 1 sites), and `checkRefineModel` (config.go:237) is a 5th provider switch.

## Global Constraints

- Work on branch `feat/backend-decoupling`; before every commit run `git branch --show-current`, never commit on `master`.
- Every task commit adds an entry to `docs/CHANGELOG.md` under a `## [Unreleased]` section (created in Task 1, higher versions stay on top): English line then Chinese line on adjacent lines, one short line per language.
- Final task renames `[Unreleased]` → `## [0.15.0] - <date>` and bumps `internal/constant.CoreVersion` (`0.14.2` → `0.15.0`) in the same commit.
- No HTTP route, JSON shape, or page behavior changes anywhere in this plan. `cmd/webui/main.go` only loses the dead `r.HTMLRender` line (handlers all render via `s.Render` → its own `renderer`, verified: zero `c.HTML(` calls).
- Never wipe `.tagfile/`; all new tests use the injected test DB, never the global.
- `go` is not on PATH in this environment: prefix every shell command with `export PATH=$PATH:/usr/local/go/bin`.
- Gate after every task: `go build ./... && go vet ./... && go test ./... -count=1` (plus `node --test tests/js/` and `bash scripts/check_frontend.sh` unchanged expectations — this plan touches no frontend files).

## Review Focus

Each line is an input class no single task's happy-path test covers; the named test in the owning task pins it.

1. **Startup migration idempotence after relocation** — a legacy `ai_frame_interval` decimal row must scale exactly once across repeated `app.Boot()` calls (CLI runs Boot on every command invocation); ledger-durable-before-write ordering must survive the move. → Task 2 `TestMigrateFrameIntervalFixedPoint` (ported) + `TestBootIdempotent`.
2. **Unknown/garbage provider values still land on Ollama** — same as today's read-side fallback, both stages, no panic; the fallback must exist in exactly one place after the registry refactor. → Task 3 `TestUnknownProviderFallsBackToOllama`.
3. **Tag path strings stay byte-identical** — separator `" / "`, missing tag → `"?"`, depth > 20 (cycles) → `"..."`, missing parent falls back to own name; the review/search pages render these exact strings. → Task 4 `TestTagPathsByIDs` parity cases.
4. **SSE broadcast semantics unchanged** — buffer-of-1 coalescing, non-blocking publish, cancel idempotent and leak-free after extraction to `eventbus`. → Task 5 `TestSubscribeChange_*` (ported) + eventbus unit tests.
5. **One instance per service per process** — `ai.Service` must hold the same service instances the command layer holds (no second state when caching arrives later); exactly one `StartWorker` per `Service` still. → Task 1 `TestNewServiceStoresInjectedDeps` / `TestAppWiresOneInstanceEach`.

---

### Task 1: Constructor injection + composition root

Remove `storage.GetDB()` from every repository and service; introduce `internal/app`, `internal/testdb`, `internal/model.Migrate`, `storage.Open`.

**Files:**
- Modify: `internal/repository/{ai,category,config,file,tag,taggroup}/repo.go` — `func NewRepository(db *gorm.DB) *Repository` (drop the `pkg/storage` import).
- Modify: `internal/service/{ai,category,config,export,file,search,tag,taggroup}/service.go` — constructors take their deps (signatures below).
- Modify: `internal/service/search/service.go:295,307,369,392,407` and `internal/service/export/service.go` — replace `storage.GetDB()` with an injected `s.db`.
- Create: `internal/model/migrate.go` — `func Migrate(db *gorm.DB) error` holding the exact 11-model AutoMigrate list currently in `internal/bootstrap/init.go:225-236`.
- Create: `pkg/storage/sqlite.go` additions — `func Open(dbPath string) (*gorm.DB, error)` (mkdir + gorm.Open with `busyTimeoutDSN` + silent logger); `InitDB` becomes `Open` + assign the global.
- Create: `internal/testdb/testdb.go` — `func New(t *testing.T) *gorm.DB`: `storage.Open(filepath.Join(t.TempDir(), "test.db"))` + `model.Migrate` + `t.Cleanup` closing the sql.DB. No global touched.
- Create: `internal/app/app.go` — see Interfaces.
- Modify: `cmd/webui/main.go:86-92` — replace the eight `NewService()` calls with `a := app.New(storage.GetDB())`, use `a.Category` … `a.AI` (keep existing variable names by aliasing, e.g. `cs := a.Category`); `aiService.StartWorker()` call site unchanged.
- Modify: `cmd/cli/main.go` — no package-level service holder: `main()` runs `bootstrap.InitDB()`, builds `a := app.New(storage.GetDB())`, and registers commands through per-package factories; `rootCmd`/`initCmd` move into `newRootCmd(a)` following the same factory pattern (no `package main` symbol is ever reached from subpackages).
- Modify: `cmd/cli/commands/{category,tag,file,search,config,export}/*.go` — each package replaces its exported package-level `var XCmd = &cobra.Command{...}` + `func init()` (flags + AddCommand) with `func NewCmd(a *app.App) *cobra.Command` that constructs the parent command, its subcommands, and their flag registrations inside the function, capturing `a` in the `Run` closures (`a.File`, `a.Tag`, `a.TagGroup`, …). Every `svc := svcX.NewService()` disappears; `grep -rn "NewService()" cmd/` must end at 0.
- Modify: existing `*_test.go` package setups that call `storage.InitDB`+`AutoMigrate` (grep `storage.InitDB` in `_test.go`: repository/ai, bootstrap, service/{category,file,config,search,ai}) — helpers switch to `testdb.New(t)` + constructor injection. Behavior of each test unchanged.

**Interfaces:**
- Produces: `app.New(db *gorm.DB) *app.App` with fields `DB, Category, Tag, Config, File, TagGroup, Search, Export, AI` (exported service pointers). `testdb.New(t) *gorm.DB`. `model.Migrate(db) error`. Constructor signatures:
  - `category.NewService(categoryRepo *repoCategory.Repository, tagRepo *repoTag.Repository)`
  - `tag.NewService(tagRepo *repoTag.Repository, categoryRepo *repoCategory.Repository)`
  - `config.NewService(configRepo *repoConfig.Repository)`
  - `file.NewService(fileRepo, tagRepo, categoryRepo, configRepo, tagGroupRepo)` (same repo set as today)
  - `taggroup.NewService(repo *repoTagGroup.Repository, tagRepo *repoTag.Repository, fileRepo *repoFile.Repository)`
  - `search.NewService(tagRepo *repoTag.Repository, tagGroupRepo *repoTagGroup.Repository, db *gorm.DB)`
  - `export.NewService(db *gorm.DB)`
  - `ai.NewService(aiRepo *repoAI.Repository, fileSvc *fileSvc.Service, tagSvc *tagSvc.Service, categorySvc *categorySvc.Service, configSvc *configSvc.Service)` — still sets `Extractor: NewFFmpegExtractor()`, `wake: make(chan struct{}, 1)`, leaves `Client`/`RefineClient` nil (test-seam contract in the struct comment must be kept).
- Consumes: nothing from earlier tasks.

- [ ] **Step 1 (RED):** write two failing tests first. `internal/service/ai/deps_inject_test.go::TestNewServiceStoresInjectedDeps` (in-package): build the five deps with their real constructors on `testdb.New(t)`, call the new `ai.NewService(...)`, assert `s.fileSvc == fileSvc` etc. — pins injection replacing self-construction. `internal/app/app_test.go::TestAppWiresOneInstanceEach`: `app.New(db)` returns all non-nil fields, `a.DB == db`, and a second `app.New(db)` yields different service pointers (per-process graph, no hidden singletons). Run: `go test ./internal/app/ ./internal/service/ai/ -run 'Inject|AppWires'` Expected: compile failure (new signatures absent).
- [ ] **Step 2:** implement repositories, services, `model.Migrate`, `storage.Open`, `testdb.New`, `app.New`; rewire `cmd/webui/main.go`; migrate the ai package tests' `setupTestDB` to `testdb.New(t)`.
- [ ] **Step 3:** migrate `cmd/cli` to the command factories (all six command packages + `newRootCmd(a)` in main); migrate remaining test packages off `storage.InitDB`.
- [ ] **Step 4:** run gate. Expected: build/vet clean, `go test ./... -count=1` all ok; `grep -rn "storage.GetDB()" internal/repository internal/service` returns nothing; `grep -rn "NewService()" cmd/` returns nothing.
- [ ] **Step 5:** CHANGELOG `[Unreleased]` entry + commit `refactor(core): inject db and dependencies into repositories and services via app composition root`.

---

### Task 2: Startup hooks to owning services; bootstrap unhooked; dead HTMLRender line

**Files:**
- Create: `internal/service/config/seed.go` — `func (s *Service) SeedDefaults() error`: move `seedDefaultConfig` body from `internal/bootstrap/init.go:36-56` (iterate `schema.All()`, insert only missing keys, keep customized values; reuse/extend the config repository with a `SeedMissing(items []model.Config) error` count-then-create operation mirroring today's logic — no new schema assumptions).
- Create: `internal/service/ai/migrate.go` — `func MigrateFrameIntervalStorage(db *gorm.DB, ledgerPath string) error` (package-level, not a Service method): move `migrateConfigStorage` + `readMigrationLedger` + `appendMigrationLedger` (init.go:104-226) verbatim, keeping the write at the DB layer — read with `db.Where(...).First(&cfg)` so `gorm.ErrRecordNotFound` stays distinguishable from a real query error, and write with `db.Model(&model.Config{}).Where("config_name = ?", KeyFrameInterval).Update("config_value", newValue)`. The value update must NOT route through `configSvc.Set`: that path runs `validateKnown`, which (i) folds not-found into an error string and (ii) could reject an out-of-range legacy decimal *after* the ledger id is already appended, stranding the row unconverted — the original bypasses validation and writes the deterministic `round(decimal × 10^FrameIntervalShift)` integer, and zero-behavior-change means that stays. Compute-then-ledger-then-write ordering and the fsync-before-value invariant are preserved. `KeyFrameInterval`/`FrameIntervalShift` are in-package already, so no cross-service constant import is reintroduced. Same log line, prefix `[ai]`.
- Modify: `internal/bootstrap/init.go` — delete the moved functions and the imports of `internal/service/ai`, `internal/service/config/schema`, `fileSvc`; `InitDB` = `backupDBIfNeeded` + `storage.InitDB` + `model.Migrate(storage.GetDB())`; add `func LedgerPath() string` (dir of the db path + `config_migrations`, same value as today) and keep the dbPath const here.
- Modify: `internal/app/app.go` — add `func (a *App) Boot(ledgerPath string)`: best-effort sequence identical to today's tail of InitDB: `ai.MigrateFrameIntervalStorage(a.DB, ledgerPath)` → `a.Config.SeedDefaults()` → `fileSvc.RepairFileTypes(a.DB)`, logging and continuing on each error exactly as before.
- Modify: `cmd/webui/main.go`, `cmd/cli/main.go` — call `application.Boot(bootstrap.LedgerPath())` right after `app.New(...)`.
- Modify: `cmd/webui/main.go` — delete line `r.HTMLRender = handlers.NewTemplateRenderer(pages)` (dead: pages render via `handlers.Server.renderer`).
- Test moves: `internal/bootstrap/init_test.go` — `TestSeed*` (5 tests) → `internal/service/config/seed_test.go` against `SeedDefaults` on `testdb.New(t)`; `TestMigrateFrameIntervalFixedPoint` → `internal/service/ai/migrate_test.go` against `MigrateFrameIntervalStorage(db, tmpLedger)` on `testdb.New(t)`. Remaining backup tests stay in bootstrap.

**Interfaces:** Consumes Task 1's `app.App`, injected config service in ai, `testdb`. Produces `app.Boot`, `config.Service.SeedDefaults`, `ai.MigrateFrameIntervalStorage(db, ledgerPath)`, `bootstrap.LedgerPath`.

- [ ] **Step 1 (RED):** move the seed/migration tests to their new packages with calls to the new methods (compile failure = RED); add `internal/app/boot_test.go::TestBootIdempotent` (fresh testdb: `Boot` twice → schema defaults present exactly once per key, ledger file has the migration id written once, no error logged as test failure). Run `go test ./internal/service/config/ ./internal/service/ai/ ./internal/app/` Expected: compile failure.
- [ ] **Step 2:** implement `seed.go`/`migrate.go`/`Boot`; slim `init.go`; rewire both mains; delete the dead `r.HTMLRender` line.
- [ ] **Step 3:** run gate. Expected: all ok; `grep -rn "internal/service" internal/bootstrap/` returns nothing; `grep -rn "r.HTMLRender" cmd/webui/main.go` returns nothing; `go test ./internal/bootstrap/ -v` shows only backup/storage tests remain.
- [ ] **Step 4:** CHANGELOG entry + commit `refactor(core): move startup hooks from bootstrap into owning services behind app.Boot`.

---

### Task 3: EndpointConfig + provider registry

**Files:**
- Modify: `internal/service/ai/provider.go` — rewrite to:
  ```go
  type EndpointConfig struct{ Provider, URL, Model, APIKey string }
  type providerSpec struct {
      label     string
      newClient func(e EndpointConfig, keepJSONFormat bool) VisionClient
  }
  var providerRegistry = map[string]providerSpec{ /* OpenAI, Anthropic, Ollama */ }
  func resolveSpec(provider string) providerSpec            // the ONLY fallback-to-ollama site
  func providerLabel(provider string) string                 // registry lookup
  func checkEndpoint(e EndpointConfig) error                 // empty-model error with registry label; the refine "off" gate stays at its caller
  func buildClient(e EndpointConfig, keepJSONFormat bool) VisionClient
  ```
  `providerLabel`/`checkProviderModel`/`newVisionClient`/`newRefineClient` keep their exact existing signatures and call sites; their bodies become `resolveSpec`+registry-driven.
- Modify: `internal/service/ai/config.go` — add `func (s Settings) visionEndpoint() EndpointConfig` and `func (s Settings) refineEndpoint() EndpointConfig` (the single per-stage field-mapping switch; unknown value → Ollama fields, mirroring `refineProviderSetting`'s fallback); `checkProviderModel(settings)` → `checkEndpoint(settings.visionEndpoint())`; `checkRefineModel` keeps its off-guard then `checkEndpoint(settings.refineEndpoint())`.
- Create: `internal/service/ai/provider_registry_test.go`.

**Interfaces:** Consumes Task 1 (injected ai service). Produces `EndpointConfig`, registry; `recognize.go`/`refine*.go` call sites untouched.

- [ ] **Step 1 (RED):** `provider_registry_test.go` with: `TestEndpointMapping` (each provider, both stages, selects the right flat fields); `TestCheckEndpointEmptyModel` (error text names the registry label per provider); `TestBuildClientPerProvider` (`%T` of returned client per provider, refineMode passed through); `TestUnknownProviderFallsBackToOllama` (label, check, build — both stages); `TestRegistryIsSingleSource` (register a fake spec into `providerRegistry` via `t.Cleanup` restore → label/check/build all honor it without touching any other function). Run `go test ./internal/service/ai/ -run 'Endpoint|Registry|FallsBack|SingleSource'` Expected: compile failure on `EndpointConfig`.
- [ ] **Step 2:** implement; run the whole ai package (667+582+1628-line existing tests must stay green — they pin the per-task client rebuild and empty-model behavior, e.g. `TestWorker_EmptyModelConfigFails`).
- [ ] **Step 3:** gate. Expected: `grep -c "switch" internal/service/ai/provider.go` → 0; behavior switches reduced from 5 (providerLabel, checkProviderModel, newVisionClient, newRefineClient, checkRefineModel) to the two endpoint-mapping switches in config.go.
- [ ] **Step 4:** CHANGELOG entry + commit `refactor(core): unify AI provider handling behind one endpoint registry and EndpointConfig`.

---

### Task 4: Tag path + tag resolution to the tag service; layering gate

**Files:**
- Create: `internal/service/tag/paths.go` — `func (s *Service) TagPathsByIDs(ids []uint) map[uint]string`: load all tags once via `s.tagRepo.List()` (in-memory traversal per AGENTS convention), build each requested path; byte-parity with the old `buildTagPath` (`" / "` join; id absent → `"?"`; root → own name; parent absent from set → own name; chain longer than 20 (covers cycles) → `"..."` prefix). Empty ids → nil map, same as old `loadTagPathMap`.
- Create: `internal/service/tag/resolve.go` — `func (s *Service) ResolveTagID(input string) (uint, error)`: move `cmd/cli/commands/file/file.go:18-40` body verbatim (numeric passthrough; `Find().ByName(input).Preload("Category")`; zero → 「标签 'X' 不存在」; multiple → the ID/category listing + 「请使用标签ID指定」 error).
- Modify: `cmd/webui/api/api.go` — delete `loadTagPathMap` and `buildTagPath` (L221-271); update the four call sites `cmd/webui/api/ai.go:358-365`, `search.go:56-73`, `file.go:382-386`, `tag.go:95` to `paths := rt.TagSvc.TagPathsByIDs(ids)` + `paths[id]`.
- Modify: `cmd/cli/commands/file/file.go` — delete `resolveTagID` and the `repoTag` import; call sites use `application.Tag.ResolveTagID(input)`.
- Create: `cmd/cli/layering_test.go` — walk `cmd/` with `go/parser`, assert no file (test or not) imports `github.com/XingfenD/tag_file/internal/repository/...`; failure lists the offending files.
- Create: `internal/service/tag/paths_test.go`, `internal/service/tag/resolve_test.go`.

**Interfaces:** Consumes Task 1 (service holds repos), Task 1 CLI `application` var. Produces `TagPathsByIDs`, `ResolveTagID`; Router/API JSON unchanged.

- [ ] **Step 1 (RED):** write both tag-service tests first: `TestTagPathsByIDs` covering root, nested (`"父 / 子"`), missing id `"?"`, orphan-parent fallback, 25-deep chain → `"..."`; `TestResolveTagID` covering numeric, unique name, ambiguous (error contains every matching ID and category name), unknown. Run `go test ./internal/service/tag/ -run 'TagPaths|ResolveTagID'` Expected: compile failure.
- [ ] **Step 2:** implement; switch the 4 api call sites + cli; run `cmd/cli/layering_test.go` against current tree first to see it FAIL on `cmd/cli/commands/file/file.go`, then pass.
- [ ] **Step 3:** gate. Expected: all ok; `grep -rn "internal/repository" cmd/` returns nothing.
- [ ] **Step 4:** CHANGELOG entry + commit `refactor(core): move tag path building and tag name resolution into tag service`.

---

### Task 5: eventbus extraction, worker state grouping, final acceptance

**Files:**
- Create: `internal/eventbus/bus.go`:
  ```go
  type Bus struct { mu sync.Mutex; subs map[chan struct{}]struct{} }
  func (b *Bus) Subscribe() (<-chan struct{}, func()) // buffer-1, coalescing, idempotent cancel
  func (b *Bus) Publish()                              // non-blocking send to every subscriber
  ```
- Create: `internal/eventbus/bus_test.go` — delivery, burst coalescing (Publish ×3 → one receive), fan-out to many, cancel-then-publish no block, cancel idempotent, zero-value Bus usable.
- Modify: `internal/service/ai/service.go` — replace `changeMu`/`changeSubs` fields with `changeBus eventbus.Bus`; keep the struct doc contract paragraphs.
- Modify: `internal/service/ai/change.go` — `SubscribeChange`/`notifyChange` become one-line delegations (public API to `cmd/webui/api/ai_events.go:38` unchanged); port the two `TestSubscribeChange_*` tests to stay as regression pins.
- Modify: `internal/service/ai/worker.go` + `grep -rn "s.wake\|notifyWake\|workerMu\|liveTaskMu\|liveTaskID\|s.run\b" internal/service/ai/*.go` — group `wake, workerMu, run, liveTaskMu, liveTaskID` into `type workerCore struct` embedded in `Service` as `w`; `StartWorker`/`StopWorker`/`notifyWake`/`setLiveTask`/`liveTask` keep signatures and delegate to `s.w`. Scope ruling (ledger it): the consume loop stays `func (w *workerCore) runWorker(s *Service)`-style methods with the business `runTask` left on `Service` — a full Worker/business file split would churn the 1628-line worker test surface for no behavioral gain; this task's deliverable is lifecycle-state ownership, matching the audit's stated consequence (multi-instance state split) rather than a cosmetic move.
- Final acceptance (same task, last commit):
  - `docs/CHANGELOG.md`: `[Unreleased]` → `## [0.15.0] - 2026-11-29`; `internal/constant.CoreVersion = "0.15.0"` in the same commit.
  - Gates: `go build ./... && go vet ./... && go test ./... -count=1`; `make build && make build-webui`.
  - Static end-states: `grep -rn "storage.GetDB()" internal/ cmd/` → only `internal/bootstrap/init.go` and `cmd/*/main.go` entry seams; `grep -rn "func NewRepository()" internal/repository` → empty; `grep -rn "func NewService()" internal/service` → empty.
  - Runtime smoke (never touch `.tagfile/` real DB; run under `temp/test_workspace`): start `go run ./cmd/webui --source temp/test_workspace --addr :8099`, curl a page + `GET /api/files` (the file tree, `HandleFileTree`), head the SSE stream `curl -m 2 -N http://localhost:8099/api/ai/events` (expect `retry:`/first frame), kill via `lsof -nP -iTCP:8099 -sTCP:LISTEN | tail -n +2 | awk '{print $2}' | xargs kill`.

- [ ] **Step 1 (RED):** eventbus tests (compile failure), then workerCore: existing ai tests must stay green across the move (they pin behavior; no new internal-reach tests needed since grep confirms tests touch none of these fields except `changeSubs` in change_test.go — update that one to go through the Bus).
- [ ] **Step 2:** implement bus + delegations + workerCore grouping.
- [ ] **Step 3:** final-acceptance checks + smoke above.
- [ ] **Step 4:** CHANGELOG version rename + constant bump + commit `chore(core): release 0.15.0 — backend decoupling acceptance`.
