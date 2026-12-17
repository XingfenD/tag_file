# AGENTS.md

## Workflow & Releases
- Dev branches: `{feat|fix|docs|chore}/{name}`. Before `git commit`, run `git branch --show-current`; if on `master`, stop and ask the user for a branch name before committing.
- Commit messages: English only (no Chinese). Use Conventional Commits `<type>(<scope>): <summary>` (`feat|fix|refactor|style|docs|test|chore`; scope such as `core`, `cli`, `webui` when applicable) — concise single-line imperative subject with no trailing period; put extra details in an optional body separated by a blank line.
- Merges into `master` always use `git merge --no-ff`, so every branch keeps a visible merge commit.
- Changelogs (newest on top): core (`internal/`, `cmd/cli/`, `pkg/`) → `docs/CHANGELOG.md` + `internal/constant.CoreVersion`; WebUI (`cmd/webui/`) → `docs/CHANGELOG_webui.md` + `cmd/webui/constant.WebuiVersion`. During branch development, record commit changes under `## [Unreleased]` without bumping versions; only bump versions and promote `## [Unreleased]` to a versioned section when merging into `master`.
- Changelog entry format: English line then Chinese line on consecutive lines, separated from other entries by a blank line; one concise line per language stating what changed, no rationale paragraphs.

## Project & Commands
- Module `github.com/XingfenD/tag_file` (capital `D`), Go 1.25.0, SQLite via GORM (`.tagfile/tagfile.db`, `AutoMigrate` only — no raw SQL migrations). No linter/CI.
- Build: `make build` (`tagfile.out`), `make build-webui` (`tagfile-webui.out`). Never build ad-hoc test binaries.
- Dev server: `make docker-demo`, then `docker run -d --name tagfile-demo -p 8090:8088 tagfile-webui-demo`. `Dockerfile.demo` builds both binaries and seeds `/demo` through `scripts/setup_demo_workspace.sh`, so the container serves the same data as `make demo`. Tear down with `docker rm -f tagfile-demo`.
- Verify: `go test ./... -count=1`, `make fe-check`, `make fe-test`. `make fe-test` runs `npm ci` first when `node_modules` is missing; jsdom (the DOM for Alpine mounts in `tests/js`) is the only JS devDependency.

## Code & Comment Discipline
- **Comments state current invariants, never diff history**: explain *why* a non-obvious constraint exists now (locks, external API quirks, ordering contracts). Put "what changed / why we moved away from X" in commit messages or CHANGELOG.
- **Forbidden comment patterns**: historical comparisons (`不再…`, `改为…`, `以前/之前…`, `原…`, `迁移后…`, `0.x.y 之前…`), process/plan traces (`Task N`, `Wave N`, `Review Focus`, `回归门`, `闸门`, `评审哨兵`, `docs/superpowers/`), and restating code or duplicating wrapped package docs.
- Keep comments terse (1–3 lines); no multi-paragraph essays.

## Testing Discipline
- **Test observable behavior and contracts, not source text or phrasing**: assert return values, state transitions, HTTP/JSON envelopes, error types (`errors.Is`/`errors.As`), and parsed DOM (`html.Parse` or JS execution) — never raw regex/substring scans over `.html`/`.js`/`.css` source.
- Never assert UI copy, error messages, tooltip/help sentences, or prompt prose unless it is a wire contract. For prompts, assert structural facts (required inputs present, forbidden keys absent), not byte-for-byte snapshots.
- Never mirror production formulas in `want`, test for already-deleted mechanisms (e.g. `!includes('__QB')`), or duplicate the same full key/order list across both service and API tests.
- **Pre-commit check**: if a comment reads like a commit message or a test breaks on a harmless wording/formatting tweak, rewrite or delete it.

## Non-Obvious Invariants
- **Root tag uniqueness**: category names and **root tag names** are globally unique (not per-category), enforced in `tag.Service.AddTag` via `ByParentAndName` (never filtering `category_id`). Nested tags are scoped to their parent; AI review inherits this. Treating it as a product decision — do not loosen casually.
- **Two tag-value systems**: `TagValue` (predefined dictionary) is independent from `TagGroupTag.TagValue` (per-association value in `idx_group_tag_val`).
- **Repositories write by identity only**: repo-layer mutations target a primary key or a loaded row (`ByID`/`ByIDs`/`*model.X`); name/path → id resolution lives in the service layer, so same-name rows can never be guessed apart by a write. Reads may query by name.
- **WebUI frontend-backend separation**: HTML/CSS/JS assets are packaged into the Go binary via `go:embed` for single-binary distribution, and Go `html/template` is restricted strictly to static layout/partial assembly (`base.html` + `templates/partials/*.html`). Never inject runtime data, version info, UI navigation/labels/icons/active states, mode flags, or `window.*` JS globals from Go into templates; keep frontend navigation, active-route state, and mode detection on the frontend and fetch all runtime data through `/api/*`.
- **WebUI API contract**: handlers answer `{ok, msg, ...extra}` via `respondOK`/`respondErr` (HTTP 400 on error). Service failures go through `respondServiceErr`, which maps `serr.NotFound`/`serr.Conflict`/`serr.Invalid` to 404/409/400 with the service wording, while any other error is logged server-side and answered with a generic 500 message — raw internal error text never reaches the client; a service wraps its own wording with `serr.NotFoundf`/`Conflictf`/`Invalidf`. Missing-row lookups answer `serr.NotFoundf`, never `(nil, nil)` + a handler-built status — `respondNotFound`/`respondConflict`/`respondInternalErr`/`respondErr` are called only inside `respondServiceErr`. `API.post`/`put` send `application/x-www-form-urlencoded` (use real `URLSearchParams` for repeatable keys) and return parsed JSON regardless of status — JS checks `data.ok`, not `try/catch`.
- **WebUI pages**: `handlers.Pages` is the single registry (template name + gin route only); `main.go` parses templates from it and `RegisterRoutes` serves them. `Render` executes templates with zero data — the sidebar and command palette render client-side from `static/js/core/routes.js`, mode detection (e.g. `/files/recommend`) from `location.pathname`. Adding a page is one registry entry plus its template (and a `routes.js` entry when it shows in the nav).
- **WebUI DELETE & wildcards**: `API.del` sends bodyless `DELETE`, so DELETE handlers must read `c.Query`/`c.Param` only (never `c.PostForm`). Gin `*path` wildcards include a leading `/` while `File.FilePath` is relative — strip it before lookup.
- **No hand-built HTML strings**: never assemble markup by concatenating HTML strings in JS or Go. Use Go templates/partials, declarative Alpine bindings (`x-for`/`x-if`/`x-text`/attribute bindings), or DOM APIs (`createElement`, `textContent`, `setAttribute`).
- **Recursive UI**: the tag tree is rendered in JS because Alpine has no recursive templates; build its nodes with DOM APIs, never HTML strings.
