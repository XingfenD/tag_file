# Post-Audit Remaining Work Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Finish the post-audit cleanup — remove dead code, repair misleading tests, collapse duplicated implementations, and make comments state only current invariants — without changing user-facing behavior except where a task explicitly fixes a defect.

**Architecture:** Three sequential phases on one branch. Phase A removes code and tests that no longer describe the system. Phase B removes duplication in AI config, task mutation, file grouping, repository SQL, error mapping, and WebUI wiring. Phase C rewrites comments. Every task leaves `go test ./...`, `make fe-check`, `make fe-test`, `make build`, and `make build-webui` green before its commit.

**Tech Stack:** Go 1.25, Gin, GORM/SQLite, Alpine.js, Node's built-in test runner, shell checks.

**Spec:** The post-audit review delivered in the 2026-12-03 session (batches 1–4). Batch 1 shipped in `7518be8`; this plan covers batches 2–4 plus the deferred WebUI DTO question.

## Global Constraints

- Work on `fix/audit-cleanup`; never commit on `master`. Run `git branch --show-current` before every commit.
- Comments state current invariants only: no `不再…`, `改为…`, `以前/之前…`, `原…`, `迁移后…`, `Task N`, `Wave N`, `Review Focus`, `回归门`, `闸门`, `评审哨兵`.
- Tests assert observable behavior: return values, state transitions, JSON envelopes, `errors.Is`/`errors.As`, parsed DOM. Never exact Chinese UI copy, prompt prose, raw SQL strings, or `.js`/`.html` source substrings.
- Services never call `db.*`/`tx.*` GORM methods and never import another domain's repository (guard: `internal/service/layering_test.go`).
- Root tag names are globally unique; nested tags are scoped to their parent. Do not loosen `tag.Service.AddTag`.
- WebUI envelope: `{ok, msg, ...}`; service errors go through `serr.NotFoundf`/`Conflictf`/`Invalidf` so `respondServiceErr` maps them to 404/409/400.
- Version bumps: core changes update `internal/constant.CoreVersion`; WebUI changes update `cmd/webui/constant.WebuiVersion`. Add changelog entries in the same commit, newest section on top, English line then Chinese line.
- Commit messages are Conventional Commits with a short body; no changelog rationale.

## Review Focus

- A deleted "unused" symbol still called from a template, an `init`, or a CLI command: the build passes but the page or command breaks at runtime. Each deletion task verifies with `go build ./...` plus the package's tests.
- A test rewritten for behavior accidentally keeps asserting a wording or SQL fragment: it will fail on the next harmless edit. Rewrites use the envelopes and error types listed above.
- The `FindPathsUnder` range rewrite changes directory-boundary semantics for names that are prefixes of each other (`a` vs `ab`): tests must cover both recursive and direct-children cases with a shared prefix.
- The AI config consolidation changes which provider fields a stage reads: a task using the wrong stage's fields would send the refine key to the vision endpoint. Tests assert the resolved `EndpointConfig` per provider and stage.
- Removing `RegisterBlockForTest` while registry tests still share one local registry turns them order-dependent: each subtest constructs its own `NewRegistry`.

---

## Phase A — Batch 2: dead code and misleading tests

### Task A1: Drop the orphan diff-state file

**Files:**
- Modify: `internal/service/file/diff.go:13-38`, `internal/service/file/diff.go:101`
- Modify: `internal/service/file/scan.go:18-38` (remove `diffState` and `fileEntry` if unused elsewhere)

**Interfaces:**
- Consumes: nothing new.
- Produces: `DiffUnindexed` keeps its signature `(dir string, recursive bool) (*DiffResult, error)`; only the `.tagfile/diff_state` write disappears.

- [ ] **Step 1: Confirm nothing reads the file**

Run: `rg -n 'diff_state' --glob '*.go' --glob '*.js' --glob '*.html'`
Expected: only `internal/service/file/diff.go` writer lines; no reader.

- [ ] **Step 2: Delete `saveDiffState` and its call**

Remove the function from `diff.go`, remove `s.saveDiffState(result)` before `return result, nil`, and delete `diffState`/`fileEntry` from `scan.go` if `rg -n '\bfileEntry\b|\bdiffState\b' internal/service/file` reports only their declarations.

- [ ] **Step 3: Verify scan/diff behavior is unchanged**

Run: `go test ./internal/service/file -run 'TestScan|TestDiff|TestImport' -count=1`
Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add internal/service/file
git commit -m "refactor(file): stop persisting an unread diff_state file"
```

### Task A2: Remove `RegisterBlockForTest`

**Files:**
- Modify: `pkg/configschema/registry_block.go:150-176`
- Modify: `pkg/configschema/registry_block_test.go` (all 11 call sites, shared `testReg`)

**Interfaces:**
- Consumes: `configschema.NewRegistry(blocks ...ConfigBlockDescriptor) *Registry` already exists.
- Produces: tests construct a fresh registry per subtest; `Registry.RegisterBlock` stays.

- [ ] **Step 1: Rewrite the registry test fixture**

Replace the shared `var testReg = configschema.NewRegistry()` with a per-test helper:

```go
func newTestRegistry() *configschema.Registry { return configschema.NewRegistry() }
```

In each subtest, call `testReg := newTestRegistry()` and `testReg.RegisterBlock(...)`. Delete tests whose only subject is "this is not a global singleton" (`registry_block_test.go:315-346`) — `NewRegistry` returning independent values is already asserted by construction elsewhere.

- [ ] **Step 2: Delete the helper and its interface**

Remove `testCleanup` and `RegisterBlockForTest` from `registry_block.go`. Verify no reference remains:

Run: `rg -n 'RegisterBlockForTest|testCleanup' --glob '*.go'`
Expected: no output.

- [ ] **Step 3: Run the package tests**

Run: `go test ./pkg/configschema -count=1 -shuffle=on`
Expected: PASS, including with shuffled order.

- [ ] **Step 4: Commit**

```bash
git add pkg/configschema
git commit -m "refactor(configschema): drop the test-only register helper"
```

### Task A3: Delete unused service and pkg API

**Files:**
- Modify: `internal/service/ai/query.go` (delete `PendingCountByFile`)
- Modify: `internal/service/ai/provider.go` (delete `NewOpenAIClient`, `NewAnthropicClient`, `NewOllamaClient`)
- Modify: `internal/service/ai/refine_prompt.go` (delete exported `BuildRefinePrompt`) and `internal/service/ai/refine_prompt_test.go`
- Modify: `internal/service/tag/service.go` (delete `GetDescendantIDs`, `FindByIDs`)
- Modify: `internal/service/config/service.go` (delete `SearchConfigs`)
- Modify: `pkg/vlm/vlm.go` (delete `WithTimeout`, `WithMaxTokens`, `WithHTTPClient`)

**Interfaces:**
- Consumes: nothing.
- Produces: `formatRefinePrompt` stays; `vlm.WithJSONMode` and `vlm.Option` stay.

- [ ] **Step 1: Verify each candidate is declaration-only in production**

Run for each symbol:
`rg -n '\bSYMBOL\b' --glob '*.go' --glob '!*_test.go'`
Expected: only the declaration (and its doc comment). If a production call exists, leave that symbol out of this task.

- [ ] **Step 2: Delete the symbols and any test that only tested them**

`refine_prompt_test.go` currently calls `BuildRefinePrompt`; if the test does not cover `formatRefinePrompt`, retarget it to `formatRefinePrompt` before deleting. Delete option tests in `pkg/vlm` only if they exist for the removed options.

- [ ] **Step 3: Run affected packages**

Run: `go test ./internal/service/ai ./internal/service/tag ./internal/service/config ./pkg/vlm -count=1`
Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add internal/service pkg/vlm
git commit -m "refactor: remove exported API with no production callers"
```

### Task A4: Delete unused repository API

**Files:**
- Modify: `internal/repository/file/mutation.go` (delete `SetFileSize`)
- Modify: `internal/repository/category/mutation.go` (delete `DeleteOperation` and `ByName`)
- Modify: `internal/repository/tag/query.go` (delete `ByParent`, `GetDescendantIDsMultiMap`, and `FindByIDs` once A3 removes its service caller)
- Modify: `internal/repository/tag/value.go` (delete `HasValues`)
- Modify: `internal/repository/taggroup/group.go` (delete `GroupUpdateOperation.SetDescription` if unused)
- Modify: `internal/repository/{category,tag,taggroup}/repo.go` (delete `Transaction` when unused)

**Interfaces:**
- Consumes: nothing.
- Produces: `WithTx` stays everywhere; only `Repository.Transaction` is a deletion candidate.

- [ ] **Step 1: Verify with references**

Run: `rg -n 'SetFileSize|DeleteOperation|\.ByParent\(|GetDescendantIDsMultiMap|HasValues|SetDescription' internal --glob '*.go'`
Expected: for deletion candidates, only declarations. `SetDescription` on create/update operations stays; only the taggroup one is a candidate.

- [ ] **Step 2: Delete, then build**

Run: `go build ./...`
Expected: success. If the build fails, the symbol had a caller — restore it and drop it from this task.

- [ ] **Step 3: Run repository tests**

Run: `go test ./internal/repository/... -count=1`
Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add internal/repository
git commit -m "refactor(repository): remove unused query and mutation helpers"
```

### Task A5: Repair the misleading tests

**Files:**
- Modify: `internal/service/ai/worker_test.go` (delete `TestWorker_CutsTheAnswerBeforeMatchingIt`, delete the `按未命中处理` assertion at ~442)
- Modify: `internal/service/ai/refine_test.go:609-616`
- Modify: `cmd/webui/pages_test.go:120-127`
- Modify: `pkg/videoframe/extractor_test.go:88`

**Interfaces:**
- Consumes: existing helpers `statementCounter`, `waitFor`, `statusOf`.
- Produces: no new production code.

- [ ] **Step 1: Delete the obsolete statement-count test**

Delete `TestWorker_CutsTheAnswerBeforeMatchingIt` and its comment. The cap-before-match behavior is already pinned by the truncation test above it; the statement-count bound encodes an N+1 shape that no longer exists.

- [ ] **Step 2: Fix the unreachable TaskID assertion**

In `refine_test.go`, move the `for _, item := range got` loop out of the `if len(got) != 2` error branch so it runs on the success path, and fail the test when a suggestion's `TaskID` differs from `refine.TaskID`.

- [ ] **Step 3: Replace the empty pages loop**

In `pages_test.go`, replace the loop that skips every entry with one that asserts the registry invariant directly:

```go
for _, p := range handlers.Pages {
    if !p.ShowInNav && p.NavLabel != "" {
        t.Errorf("page %q is hidden from nav but carries label %q", p.Name, p.NavLabel)
    }
}
```

- [ ] **Step 4: Fix the slice-passing bug**

In `extractor_test.go:88`, change the fatal message argument from `min(len(frame), 3)` to `frame[:min(len(frame), 3)]`, and delete the stale "Extract cleans its own directory" comment if present.

- [ ] **Step 5: Run the affected tests**

Run: `go test ./internal/service/ai ./cmd/webui ./pkg/videoframe -count=1`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/service/ai cmd/webui/pages_test.go pkg/videoframe
git commit -m "test: repair tests that could never fail"
```

### Task A6: Remove frontend waste

**Files:**
- Modify: `cmd/webui/static/js/pages/file/groups.js:27-31`
- Modify: `cmd/webui/static/css/core/animations.css:72-79`
- Modify: `cmd/webui/static/css/core/base.css:106-113`
- Modify: `cmd/webui/static/css/components/tags.css:7` and `cmd/webui/static/css/layout/layout.css:414` and `cmd/webui/static/css/components/navigation.css:130-141`
- Modify: `scripts/check_frontend.sh:33`
- Test: `tests/js/*.mjs` for the groups page

**Interfaces:**
- Consumes: `GET /api/files/detail/:path` response already includes `detail.groups` (`FileDetailResponse.Groups`).
- Produces: `groups.js` makes one request per load.

- [ ] **Step 1: Fold the groups request into the detail request**

In `groups.js`, set `this.groups = (detailData.detail && detailData.detail.groups) || []` and delete the `/api/files/groups/...` call. Keep the error branch when `detailData.ok` is false.

- [ ] **Step 2: Remove the duplicated reduced-motion block**

Keep the block in `animations.css`; delete the duplicate in `base.css` (same `prefers-reduced-motion: reduce` selectors).

- [ ] **Step 3: Delete CSS rules with no reference**

For each of `.tags`, `.dir-header h4 code`, `.segmented a`: run `rg -n 'class="[^"]*\btags\b' cmd/webui/templates` (or the matching class token). If no template uses it, delete the rule. Keep `.segmented` itself if used.

- [ ] **Step 4: Relax the single-loader rule**

In `check_frontend.sh` change `-ne 1` to `-lt 1` so a page-specific script may be loaded by several templates. Do not move assets yet; that is a separate decision.

- [ ] **Step 5: Verify**

Run: `make fe-check && make fe-test`
Expected: both PASS.

- [ ] **Step 6: Commit**

```bash
git add cmd/webui/static scripts/check_frontend.sh tests/js
git commit -m "chore(webui): drop a duplicate request and dead styles"
```

---

## Phase B — Batch 3: duplication and structure

### Task B1: One provider-endpoint mapping for both AI stages

**Files:**
- Modify: `internal/service/ai/config.go:140-180`
- Modify: `internal/service/ai/config_schema.go` (the 8 provider fields are declared twice)
- Test: `internal/service/ai/config_test.go`, `internal/service/ai/config_schema_test.go`

**Interfaces:**
- Consumes: `EndpointConfig`, `providerRegistry`, `resolveSpec`.
- Produces:
  - `type providerFields struct{ URL, Model, APIKey string }`
  - `func endpointFrom(provider, stage string, fields map[string]providerFields) EndpointConfig`
  - `type providerFieldSet struct { ProviderKey string; Prefix string; Stage string; Defaults struct{ OllamaURL, OllamaModel, OpenAIURL, OpenAIModel, AnthropicURL, AnthropicModel string } }`
  - `func providerInputBoxes(set providerFieldSet) []*configschema.InputBoxDescriptor`

- [ ] **Step 1: Write the failing per-provider/stage test**

Add `TestSettings_EndpointResolvesPerProviderAndStage` with a table over `{provider, stage, want EndpointConfig}`: vision OpenAI reads `OpenAIURL/Model/APIKey`; vision unknown falls back to Ollama; refine Anthropic reads `RefineAnthropic*`; refine `off` falls back to Ollama fields. Assert URL, Model, APIKey, Provider, and `stage` (`""` for vision, `"整理端点的"` for refine).

- [ ] **Step 2: Run it to confirm it fails**

Run: `go test ./internal/service/ai -run TestSettings_EndpointResolvesPerProviderAndStage -count=1`
Expected: FAIL — `endpointFrom` undefined.

- [ ] **Step 3: Implement `endpointFrom` and rewrite both methods**

Build a `map[string]providerFields` in each of `visionEndpoint`/`refineEndpoint`, then call `endpointFrom`. Unknown provider maps to `ProviderOllama` inside `endpointFrom`, preserving the current fallback.

- [ ] **Step 4: Implement `providerInputBoxes` and call it twice**

In `config_schema.go`, replace the two hand-written blocks with two calls: `providerInputBoxes(visionSet)` and `providerInputBoxes(refineSet)`. Each set names its provider key, key prefix, stage label, and six defaults, so the descriptor slice is built from one table.

- [ ] **Step 5: Run config tests**

Run: `go test ./internal/service/ai -run 'TestSettings|TestConfigBlock' -count=1`
Expected: PASS, including the 21-key contract test.

- [ ] **Step 6: Commit**

```bash
git add internal/service/ai
git commit -m "refactor(ai): derive both endpoint stages from one provider table"
```

### Task B2: Share AI task mutation and make retry atomic

**Files:**
- Modify: `internal/service/ai/enqueue.go:70-121` (`RetryTask`)
- Modify: `internal/service/ai/refine_task.go:20-93` (`RefineTask`)
- Modify: `internal/service/ai/delete.go:15-40` (`DeleteTask`)
- Modify: `internal/repository/ai/*.go` if a transaction seam is missing
- Test: `internal/service/ai/enqueue_test.go`, `refine_task` tests, `delete` tests

**Interfaces:**
- Consumes: `s.aiRepo.Transaction(func(tx *gorm.DB) error)`, `s.WithTx(tx)` if present on the AI service.
- Produces:
  - `func (s *Service) mutateTask(taskID uint, fn func(*model.AITask) error) (*model.AITask, error)`
  - `RetryTask` deletes pending suggestions and creates the retry task inside one transaction.

- [ ] **Step 1: Write the failing atomicity test**

`TestRetryTask_KeepsPendingSuggestionsWhenCreateFails`: seed a file with one pending suggestion and a task; make task creation fail (drop `ai_tasks` after the read, or inject a repo error via the existing seam); call `RetryTask`; assert the pending suggestion still exists and the error is non-nil.

- [ ] **Step 2: Run it to confirm it fails**

Run: `go test ./internal/service/ai -run TestRetryTask_KeepsPendingSuggestionsWhenCreateFails -count=1`
Expected: FAIL — suggestion gone.

- [ ] **Step 3: Extract `mutateTask`**

It locks, loads the task, rejects `TaskRunning`, calls `fn`, and saves. `RetryTask`, `RefineTask`, and `DeleteTask` each pass their own mutation; the running guard and not-found error live in one place. Keep `notifyChange()` in each exported method after a successful mutation.

- [ ] **Step 4: Wrap delete-pending + create in one transaction**

In `RetryTask`, call `s.aiRepo.Transaction` and perform both writes on the transaction-bound repository. Remove the duplicated `RawSourceID` reimplementation in `refine_task.go` in favor of the shared helper.

- [ ] **Step 5: Run the AI tests**

Run: `go test ./internal/service/ai -count=1`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/service/ai internal/repository/ai
git commit -m "refactor(ai): share task mutation and make retry atomic"
```

### Task B3: Collapse file group tag/untag duplication

**Files:**
- Modify: `internal/service/file/group.go:115-215`, `internal/service/file/group.go:277-301`
- Modify: `internal/service/file/tag.go:22-150` (reuse the shared resolver)
- Test: `internal/service/file/group_test.go`

**Interfaces:**
- Consumes: `s.fileRepo.Find().ByPath`, `s.tagGroupRepo.FindGroupByID`, `s.tagSvc.FindByID`, `s.tagGroupRepo.HasTagValue`.
- Produces: `func (s *Service) resolveGroupTarget(filePath string, groupID uint, tagID uint) (*model.File, *model.TagGroup, *model.Tag, error)`

- [ ] **Step 1: Add a behavior test for the name-based wrappers**

`TestTagFileByGroupName_TagsOnceWithOneLookupSet`: create a file with a named group, call `TagFileByGroupName`, assert one `idx_group_tag_val` row and `TagCnt == 1`. This test must pass before and after the refactor.

- [ ] **Step 2: Extract `resolveGroupTarget`**

It returns the file (not-found → `serr.NotFoundf`), the group (missing → `serr.NotFoundf`, wrong owner → `serr.Conflictf`), and the tag (missing → `serr.NotFoundf`). `tagFileToGroup` and `untagFileFromGroup` call it.

- [ ] **Step 3: Make the name-based wrappers resolve once**

`TagFileByGroupName`/`UntagFileByGroupName` resolve the group by name, then call the ID-based path without a second file lookup: pass the resolved `*model.File` into an internal `tagResolved(file, group, tag, value)`.

- [ ] **Step 4: Run file tests**

Run: `go test ./internal/service/file -count=1`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/service/file
git commit -m "refactor(file): resolve a group target once for tag and untag"
```

### Task B4: Batch config writes and short-circuit an exhausted random pool

**Files:**
- Modify: `internal/repository/config/mutation.go:18-75`
- Modify: `internal/repository/file/query.go:198-230`
- Test: `internal/repository/config/mutation_test.go` (new), `internal/repository/file/query_test.go` (new)

**Interfaces:**
- Consumes: `clause.OnConflict`.
- Produces: `SetMany` performs one multi-row upsert; `SeedMissing` performs one `INSERT ... ON CONFLICT DO NOTHING`; `RandomOperation.Exec` skips the doomed query when `Remaining == 0`.

- [ ] **Step 1: Write repository tests**

- `TestSetMany_UpsertsAllRows`: three keys, two pre-existing; assert all three values and `Count == 3`.
- `TestSeedMissing_InsertsOnlyMissing`: seed one of three; assert that one keeps its value and the other two appear.
- `TestRandomFile_ExhaustedReturnsWholeScopeWithoutExtraDraw`: a scope of one already-excluded file returns it with `Exhausted == true`, and the repo issues no `Take` against the empty filtered set (assert via a GORM logger that counts `LIMIT 1` statements, or by asserting returned file equals the excluded one).

- [ ] **Step 2: Run them to confirm they fail**

Run: `go test ./internal/repository/config ./internal/repository/file -count=1`
Expected: FAIL for the new tests.

- [ ] **Step 3: Implement one-statement writes**

`SetMany`: build `[]model.Config` and `Create` once with `clause.OnConflict{Columns: config_name, DoUpdates: config_value}`. `SeedMissing`: same with `DoNothing: true`.

- [ ] **Step 4: Short-circuit the empty draw**

In `Exec`, when `pool.Remaining == 0` and `pool.Total > 0`, set `pool.Exhausted = true` and draw directly from `op.base()` instead of running `q.Order("RANDOM()")` first.

- [ ] **Step 5: Run repository tests**

Run: `go test ./internal/repository/... -count=1`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/repository/config internal/repository/file
git commit -m "perf(repository): batch config writes and skip an empty random draw"
```

### Task B5: Make `FindPathsUnder` index-friendly

**Files:**
- Modify: `internal/repository/file/query.go:287-300`
- Modify: `internal/model/file.go` if `file_path` needs an index (check first)
- Test: `internal/repository/file/query_test.go`

**Interfaces:**
- Consumes: existing `FindPathsUnder(prefix string, recursive bool)`.
- Produces: same signature; predicate becomes `file_path >= ? AND file_path < ?` with a half-open upper bound derived from the prefix, plus the existing direct-children rule.

- [ ] **Step 1: Check the index**

Run: `rg -n 'file_path' internal/model/file.go`
Expected: an index tag or unique tag on `file_path`. If absent, add `gorm:"index"` and rely on `AutoMigrate`.

- [ ] **Step 2: Write semantics tests**

`TestFindPathsUnder_SharedPrefixStaysInsideDirectory`: rows `a/1.jpg`, `ab/2.jpg`, `a/b/3.jpg`; recursive `a` returns `a/1.jpg` and `a/b/3.jpg`; non-recursive `a` returns only `a/1.jpg`. Also include a non-ASCII directory (`中文/图.jpg`) to pin rune/byte handling.

- [ ] **Step 3: Implement the range predicate**

Upper bound: append the highest byte that keeps the prefix exclusive (`prefix + "\xff"` is wrong for UTF-8; increment the last byte of the prefix and compare with `<`). Keep the non-recursive rule expressed on the remainder (`instr(substr(file_path, length(?), 1), '/') = 0`) or an equivalent exact check.

- [ ] **Step 4: Assert the query plan uses the index**

Add a test that runs `EXPLAIN QUERY PLAN` for the same predicate and requires the output to contain `USING INDEX` (not `SCAN files`).

- [ ] **Step 5: Run tests**

Run: `go test ./internal/repository/file ./internal/service/file -count=1`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/repository/file internal/model/file.go
git commit -m "perf(repository): range-scan file paths under a directory"
```

### Task B6: Map user errors to `serr` and allow clearing descriptions

**Files:**
- Modify: `internal/service/category/service.go` (`RemoveCategory`, `UpdateCategory`)
- Modify: `internal/service/tag/service.go` (`UpdateTag`, `UpdateTagValue` paths)
- Modify: `internal/service/config/service.go` (`Set`, `SetGroup`, `Find`)
- Modify: `internal/service/search/service.go` (query validation and wrapped failures)
- Test: `internal/service/{category,tag,config,search}/*_test.go`

**Interfaces:**
- Consumes: `internal/service/serr` (`NotFoundf`, `Conflictf`, `Invalidf`).
- Produces: user-caused failures satisfy `errors.Is(err, serr.X)`; `UpdateCategory`/`UpdateTag` accept an explicit `*string` description where the CLI/WebUI needs to clear it.

- [ ] **Step 1: Write failing error-type tests**

For each of: removing an unknown category, updating an unknown tag, saving an unknown config group, and a search query with `logic: "xor"` — assert `errors.As`/`errors.Is` against the intended `serr` kind (404/409/400 mapping). Assert no `500` through `respondServiceErr` in one API test per service.

- [ ] **Step 2: Write failing clear-description tests**

`TestUpdateCategory_ClearsDescription`: create with "x", update with `""`, assert stored `""`. Same for tags.

- [ ] **Step 3: Run to confirm failure**

Run: `go test ./internal/service/category ./internal/service/tag ./internal/service/config ./internal/service/search -count=1`
Expected: FAIL on the new assertions.

- [ ] **Step 4: Convert and update signatures**

Replace bare `fmt.Errorf` with `serr.*` only for user-caused errors; keep wrapped infrastructure failures as `fmt.Errorf("...: %w", err)`. For descriptions, change the service update methods to take `*string` (nil = keep, non-nil = write including empty) and update the two API handlers and one CLI path.

- [ ] **Step 5: Run tests**

Run: `go test ./internal/... ./cmd/... -count=1`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/service cmd
git commit -m "fix(service): report user errors as serr and allow clearing descriptions"
```

### Task B7: Make the command palette read `handlers.Pages`

**Files:**
- Modify: `cmd/webui/templates/base.html` (emit the nav list before `core/nav.js`)
- Modify: `cmd/webui/static/js/core/nav.js:9-17`
- Test: `tests/js/nav.test.mjs`

**Interfaces:**
- Consumes: the `Nav` value already injected into `base.html`.
- Produces: `window.TAGFILE_COMMAND_ITEMS = [{label, hint, href}, ...]`; `COMMAND_ITEMS` is deleted.

- [ ] **Step 1: Update the JS test**

`command palette items mirror the injected nav list`: stub `window.TAGFILE_COMMAND_ITEMS` with one entry, load `nav.js`, and assert `Alpine.store('palette').items` equals it.

- [ ] **Step 2: Emit the list from the template**

In `base.html`, before the `nav.js` script tag, render:

```html
<script>window.TAGFILE_COMMAND_ITEMS = [{{range $i, $p := .Nav}}{{if $i}},{{end}}{label: {{printf "%q" $p.NavLabel}}, href: {{printf "%q" $p.Route}}}{{end}}];</script>
```

`nav.js` uses `window.TAGFILE_COMMAND_ITEMS || []`.

- [ ] **Step 3: Verify**

Run: `make fe-check && make fe-test`
Expected: PASS; the palette still lists all seven pages.

- [ ] **Step 4: Commit**

```bash
git add cmd/webui/templates/base.html cmd/webui/static/js/core/nav.js tests/js/nav.test.mjs
git commit -m "refactor(webui): drive the command palette from the page registry"
```

### Task B8: One file DTO mapper and a globbed partial list

**Files:**
- Modify: `cmd/webui/api/file_detail.go` (add `fileItemOf`, `fileTagItemOf`)
- Modify: `cmd/webui/api/search.go`, `cmd/webui/api/file_tree.go`, `cmd/webui/api/random.go` if they build `FileItem`
- Modify: `cmd/webui/main.go:40-55` (replace the 14-entry slice with a glob)

**Interfaces:**
- Consumes: `model.File`, `tagSvc.TagPathsByIDs`.
- Produces: `func fileItemOf(f model.File) FileItem`, `func fileTagItemOf(t model.Tag, path string) FileTagItem`, and `partialTemplates` computed by `fs.Glob`.

- [ ] **Step 1: Write a mapper test**

`TestFileItemOf_MapsEveryWireField`: a `model.File` with all fields set maps to every `FileItem` field, including `TagDone` and `AIStatus` where applicable.

- [ ] **Step 2: Replace the four inline literals**

Use `fileItemOf` in `search.go`, `file_detail.go`, and `file_tree.go`; use `fileTagItemOf` where the same three fields are copied.

- [ ] **Step 3: Glob the partials**

Replace the literal slice with `fs.Glob(templateFS, "templates/partials/*.html")`, failing startup when the glob errors. Keep the existing test that every partial define is referenced.

- [ ] **Step 4: Run API and webui tests**

Run: `go test ./cmd/webui/... -count=1`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add cmd/webui
git commit -m "refactor(webui): share the file DTO mapper and glob partials"
```

### Task B9: Fill the repository test gap on core SQL

**Files:**
- Create: `internal/repository/category/query_test.go`
- Create: `internal/repository/tag/query_test.go`
- Create: `internal/repository/file/mutation_test.go`
- Test: `internal/testdb`

**Interfaces:**
- Consumes: `testdb.New(t)`.
- Produces: behavior tests for the three highest-risk queries, not SQL-string snapshots.

- [ ] **Step 1: Cover category find/search**

Search by keyword matches name and description, respects offset/limit, and returns the total independent of paging.

- [ ] **Step 2: Cover tag tree queries**

`ByParentAndName` distinguishes root (parent nil) from nested; root uniqueness is global (a same-name root in another category is found).

- [ ] **Step 3: Cover file mutation counters**

`IncrementTagCnt` never goes below zero when decremented more than incremented (or document and assert the actual contract).

- [ ] **Step 4: Run**

Run: `go test ./internal/repository/... -count=1 -shuffle=on`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/repository
git commit -m "test(repository): cover category, tag, and file core queries"
```

### Task B10: Repository writer hygiene

**Files:**
- Modify: `internal/repository/taggroup/group.go:14-19` (`CreateGroupsBatch`)
- Modify: `internal/model/tag_group.go:22` (redundant single-column index on `group_id`)
- Modify: `internal/repository/category/query.go:41`, `internal/repository/file/query.go:43`, `internal/repository/tag/mutation.go:126` (nil guards on builder fields)
- Test: `internal/repository/taggroup/group_test.go`, `internal/repository/file/query_test.go`

**Interfaces:**
- Consumes: SQLite's default bound-variable ceiling (`SQLITE_MAX_VARIABLE_NUMBER`, 999 on old builds, 32766 on new). Use a chunk size of 500 rows.
- Produces: `CreateGroupsBatch(groups []model.TagGroup) error` keeps its signature and inserts in chunks; builders return `(nil, serr.Invalidf(...))` or panic-free errors when a required field was never set.

- [ ] **Step 1: Write the chunking test**

`TestCreateGroupsBatch_SplitsLargeInsert`: 1200 groups; assert all rows exist and no error. (This fails on the current single-statement insert with a bound-variable error on builds capped at 999.)

- [ ] **Step 2: Write the builder-guard test**

`TestTagUpdate_UnsetNameIsRejected`: `tagRepo.Update(tag).SetParentID(nil).Exec()` returns an error instead of dereferencing nil.

- [ ] **Step 3: Implement chunked inserts and nil guards**

Chunk by 500; return the first chunk error. For each builder, validate the required pointer before building the update map.

- [ ] **Step 4: Trim the redundant index tag**

Remove the single-column `group_id` index tag. Note in the commit body that `AutoMigrate` will not drop it from existing databases; it is harmless there.

- [ ] **Step 5: Run tests**

Run: `go test ./internal/repository/... ./internal/model/... -count=1`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/repository internal/model
git commit -m "fix(repository): chunk large group inserts and guard unset builder fields"
```

### Task B11: One deadline per VLM request

**Files:**
- Modify: `pkg/vlm/vlm.go:120-225`
- Test: `pkg/vlm/contract_test.go` or a new `pkg/vlm/timeout_test.go`

**Interfaces:**
- Consumes: `Option`, `WithJSONMode`.
- Produces: `http.Client.Timeout` is never set on the shared client; each call derives its deadline from `cfg.timeout` via `context.WithTimeout`.

- [ ] **Step 1: Write the failing deadline test**

Start an `httptest` server that sleeps 100 ms; configure a 20 ms timeout; assert the call returns an error satisfying `errors.Is(err, context.DeadlineExceeded)` (not `*url.Error` with "Client.Timeout exceeded"). With both timeouts set today, the client-level one wins and the error kind differs.

- [ ] **Step 2: Run to confirm it fails**

Run: `go test ./pkg/vlm -run TestTimeout_ReportsContextDeadline -count=1`
Expected: FAIL.

- [ ] **Step 3: Drop the client-level timeout**

Remove `Client.Timeout = cfg.timeout`; keep the per-request context. Ensure `http.Client` is still reused across calls.

- [ ] **Step 4: Run tests**

Run: `go test ./pkg/vlm -count=1 -race`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add pkg/vlm
git commit -m "fix(vlm): let the request context own the deadline"
```

### Task B12: Slim the AI test suite

**Files:**
- Split: `internal/service/ai/worker_test.go` (1620 lines) into `recognize_test.go` and `worker_test.go`
- Modify: duplicated `VisionClient` fakes across `internal/service/ai/*_test.go` into one `stubClient`
- Modify: `internal/service/config/service_test.go:141-165` (`aiGroupLegal` hardcodes 21 keys)
- Modify: `internal/service/ai/config_schema_test.go` (21 keys written three times)

**Interfaces:**
- Consumes: `ai.VisionClient` (`Recognize(ctx, prompt, images) (string, error)`).
- Produces: one `stubClient` with fields `out string`, `err error`, `calls int`, `hold chan struct{}`; tests set only what they need.

- [ ] **Step 1: Move synchronous pipeline tests out of the worker lifecycle**

Tests that assert parse/truncate/single-frame-bad-JSON behavior call the synchronous function directly (`recognizeOnce`/`buildSuggestions`/`ParseSuggestions`) instead of `StartWorker` + `waitFor`. Move them to `recognize_test.go` with the same assertions; keep lifecycle, shutdown, restart, and concurrency tests in `worker_test.go`.

- [ ] **Step 2: Replace the five fakes with `stubClient`**

Delete the local fake types; keep `fakeExtractor` (a different interface). Behavior differences are expressed by setting `stubClient` fields.

- [ ] **Step 3: Derive the legal AI config map from the block**

In `internal/service/config/service_test.go`, build `aiGroupLegal()` from `aiSvc.ConfigBlock().InputBoxDescriptorList`: for each descriptor, use a per-key legal override when the default is not valid for the test, else the descriptor's default. Add one test asserting the helper covers every key, so a new key cannot silently escape.

- [ ] **Step 4: De-duplicate the schema test**

In `ai/config_schema_test.go`, assert structural facts (every descriptor has a key in the block, provider fields pair with `ShowIf`, secrets use `Secret`) instead of restating all 21 keys three times.

- [ ] **Step 5: Fold the micro-files**

Merge test files under 70 lines into the suite that owns their subject (parse cases into `recognize_test.go`, frame fixtures into `frames_test.go`), keeping each file's test names unchanged.

- [ ] **Step 6: Run the suites**

Run: `go test ./internal/service/ai ./internal/service/config -count=1 -shuffle=on`
Expected: PASS with the same test count as before minus the deleted obsolete tests.

- [ ] **Step 7: Commit**

```bash
git add internal/service/ai internal/service/config
git commit -m "test(ai): split pipeline tests and share one stub client"
```

---

## Phase C — Batch 4: comments

### Task C1: Correct comments that contradict the code

**Files:**
- Modify: `internal/service/ai/prompt.go:80-81`, `cmd/cli/commands/tag/tag.go:26` (root tag uniqueness is global)
- Modify: `internal/service/file/list.go:151-158` (remove "without reading the table")
- Modify: `cmd/cli/commands/search/search.go:45`, `cmd/cli/commands/config/config.go:15` (remove nonexistent flags/keys)
- Modify: `pkg/videoframe/extractor_test.go:43-44`, `internal/repository/search/repo_test.go:48,63`
- Modify: `cmd/webui/static/js/pages/file/tree.js:4,30-31`, `cmd/webui/static/js/core/utils.js:302-303`, `cmd/webui/static/js/pages/file/detail.js:337`, `cmd/webui/static/css/components/config.css:65-66`
- Modify: `cmd/webui/api/routes_smoke_test.go:15` (match the real route count)

**Interfaces:**
- Consumes: nothing.
- Produces: comment-only changes.

- [ ] **Step 1: Fix each listed comment to match current behavior**

Read the code next to the comment; write the invariant it actually enforces, or delete the sentence when there is none.

- [ ] **Step 2: Make the route-coverage comment honest**

Either add the missing nine AI routes to `routes_smoke_test.go` or reword the comment to name the subset it covers. Prefer adding the routes.

- [ ] **Step 3: Verify**

Run: `go test ./... -count=1 && make fe-check`
Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add -A
git commit -m "docs: correct comments that describe a different system"
```

### Task C2: Remove history and process traces

**Files:**
- Modify: `cmd/webui/api/config.go:13`, `pkg/configschema/schema.go:15-16`, `internal/app/app.go:4`, `internal/testdb/testdb.go:13`, `internal/repository/tag/query.go:271-272`
- Modify: `internal/service/file/rename_test.go:62-63`, `internal/service/file/scan_path_test.go:19-20`
- Modify: `internal/service/ai/prompt.go:69`, `internal/service/ai/parse_test.go:25-35`, `internal/service/ai/worker_test.go:710,766,793,1079,1327`, `internal/service/ai/config_test.go:116,137`, `internal/service/ai/provider_adapter_test.go:3`
- Modify: `cmd/webui/static/js/core/utils.js:389`

**Interfaces:**
- Consumes: nothing.
- Produces: comment-only changes.

- [ ] **Step 1: Rewrite or delete each trace**

Delete `不再…`/`改为…`/`以前…`/`本轮修复`/`Before the fix`/`With the old …` sentences. Where a sentence carries a real constraint, restate the constraint in the present tense.

- [ ] **Step 2: Verify the AGENTS grep is clean**

Run:
```bash
rg -n '不再[^。]*[，。]|改为|以前|之前|原来|原实现|本轮|修复前|Before the fix|old sync\.Once|Task [0-9]|Wave [0-9]|评审哨兵|闸门' --glob '*.go' --glob '*.js' --glob '*.css'
```
Expected: only legitimate product copy, no comment hits.

- [ ] **Step 3: Commit**

```bash
git add -A
git commit -m "docs: drop change-history comments"
```

### Task C3: Trim prose comments and cross-layer duplication

**Files:**
- Modify: `internal/service/ai/service.go`, `enqueue.go`, `refine.go`, `review.go`
- Modify: `cmd/webui/api/ai.go`, `cmd/webui/main.go:118-127`
- Modify: `cmd/webui/static/js/pages/config/main.js:1-17`, `internal/service/file/dirs.go:13-25`
- Modify: `cmd/webui/static/js/core/components.js` where it restates `partials/*.html`
- Modify: `pkg/vlm/anthropic.go:68-69`, `pkg/storage/sqlite_test.go:41-45` (business concepts in reusable `pkg/`), and the `WithTx` comments in `internal/service/{category,tag,file}` that name the "review gate" caller

**Interfaces:**
- Consumes: nothing.
- Produces: no comment over three lines that restates code or duplicates a lower layer's package doc.

- [ ] **Step 1: Trim to the contract**

Keep at most three lines per comment: what the caller must guarantee, what the code guarantees, and any ordering/locking constraint. Delete narrative explanations already covered by the package doc.

- [ ] **Step 2: Remove the duplicated prompt/template prose**

In `api/ai.go`, reference the service behavior instead of restating it. In `components.js`, delete the copied template fragment comments.

- [ ] **Step 3: Verify**

Run: `go test ./... -count=1 && make fe-check`
Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add -A
git commit -m "docs: trim prose comments to their contracts"
```

---

## Not in this plan

These are real findings, deliberately left out because each is its own project and none blocks the phases above:

- **Frontend module split** — `core/tree.js` (659 lines) mixes fetching, HTML building, timers, and a global tooltip; `core/utils.js` mixes single-page helpers and a duplicated media-extension table; `pages/search/main.js` builds HTML with token replacement and re-inits whole Alpine trees. Splitting these changes rendering behavior and needs its own design + visual review.
- **`detailStamp` and the search template rewrite** — both are coupled to the HTML structure; do them together with the module split.
- **CLI `file.go` monolith** (430 lines) and the `Run`/`RunE` mix — low risk today; converting one command at a time is fine as a background cleanup, but it does not change behavior.
- **Package-level test databases** (`testDB`, `wsDB`) — removing them unlocks `t.Parallel()` but touches every API and file-service test. B9 adds repository tests with per-test DBs; the existing suites stay sequential for now.
- **Dropping the redundant `group_id` index from existing databases** — `AutoMigrate` never drops indexes; a real drop needs an explicit migration, which conflicts with the AutoMigrate-only rule.

---

## Phase D — Deferred decision

### Task D1 (optional, needs approval): remove `cmd/webui/api -> internal/model`

**Files:**
- Modify: `internal/service/{tag,category,file,ai}` (add view DTOs or read methods)
- Modify: `cmd/webui/api/{ai,category,file_detail,tag}.go`
- Test: `cmd/webui/api/*_test.go`

**Interfaces:**
- Consumes: current service return types.
- Produces: service-level view structs; API handlers stop importing `internal/model`.

- [ ] **Step 1: Decide the DTO home**

Either (a) services return view structs defined beside them, or (b) add narrow read methods (`TagsForSelect`, `CategoriesPage`, `FileDetailView`). Prefer (b) for read paths and keep `model` out of `cmd/`.

- [ ] **Step 2–5: Convert one handler at a time, with its API test unchanged**

Each handler conversion is its own commit; the JSON envelope and field names must not change.

- [ ] **Step 6: Add a layering guard**

Extend `cmd/cli/layering_test.go` (or add `cmd/webui/layering_test.go`) to reject `internal/model` imports in production files under `cmd/`.

---

## Execution order and gates

1. Phase A (A1→A6) — smallest diffs, highest confidence; run full gates after A6.
2. Phase B (B1→B12) — one task per commit; run the full suite after each task because B1/B2 change constructor shapes.
3. Phase C (C1→C3) — comment-only; run tests once at the end of each task.
4. Phase D only after the user approves the DTO direction.

Full gate before merging into `master`:

```bash
go test -shuffle=on -count=1 ./...
make fe-check
make fe-test
make build
make build-webui
git diff --check
```

Merge with `git merge --no-ff`.
