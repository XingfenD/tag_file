# AGENTS.md

## Workflow & Releases
- Dev branches: `{feat|fix|docs|chore}/{name}`. Before `git commit`, run `git branch --show-current`; if on `master`, stop and ask the user for a branch name before committing.
- Merges into `master` always use `git merge --no-ff`, so every branch keeps a visible merge commit.
- Changelogs (newest on top): core (`internal/`, `cmd/cli/`, `pkg/`) → `docs/CHANGELOG.md` + `internal/constant.CoreVersion`; WebUI (`cmd/webui/`) → `docs/CHANGELOG_webui.md` + `cmd/webui/constant.WebuiVersion`. Bump the version constant in the same commit.
- Changelog entry format: English line then Chinese line on consecutive lines, separated from other entries by a blank line; one concise line per language stating what changed, no rationale paragraphs.

## Project & Commands
- Module `github.com/XingfenD/tag_file` (capital `D`), Go 1.25.0, SQLite via GORM (`.tagfile/tagfile.db`, `AutoMigrate` only — no raw SQL migrations). No linter/CI.
- Build: `make build` (`tagfile.out`), `make build-webui` (`tagfile-webui.out`), dev server `go run ./cmd/webui --source <dir> --addr :8088`. Never build ad-hoc test binaries.
- Verify: `go test ./... -count=1`, `make fe-check`, `make fe-test` (or `make test` to set up `temp/test_workspace/` first).

## Code & Comment Discipline
- **Comments state current invariants, never diff history**: explain *why* a non-obvious constraint exists now (locks, external API quirks, ordering contracts). Put "what changed / why we moved away from X" in commit messages or CHANGELOG.
- **Forbidden comment patterns**: historical comparisons (`不再…`, `改为…`, `以前/之前…`, `原…`, `迁移后…`, `0.x.y 之前…`), process/plan traces (`Task N`, `Wave N`, `Review Focus`, `回归门`, `闸门`, `评审哨兵`, `docs/superpowers/`), and restating code or duplicating wrapped package docs.
- Keep comments terse (1–3 lines); no multi-paragraph essays.

## Testing Discipline
- **Test observable behavior and contracts, not source text or phrasing**: assert return values, state transitions, HTTP/JSON envelopes, error types (`errors.Is`/`errors.As`), and parsed DOM (`html.Parse` or JS execution) — never raw regex/substring scans over `.html`/`.js`/`.css` source.
- Never assert exact Chinese UI copy, tooltip/help sentences, or prompt prose unless it is a wire contract. For prompts, assert structural facts (required inputs present, forbidden keys absent), not byte-for-byte snapshots.
- Never mirror production formulas in `want`, test for already-deleted mechanisms (e.g. `!includes('__QB')`), or duplicate the same full key/order list across both service and API tests.
- **Pre-commit check**: if a comment reads like a commit message or a test breaks on a harmless wording/formatting tweak, rewrite or delete it.

## Non-Obvious Invariants
- **Root tag uniqueness**: category names and **root tag names** are globally unique (not per-category), enforced in `tag.Service.AddTag` via `ByParentAndName` (never filtering `category_id`). Nested tags are scoped to their parent; AI review inherits this. Treating it as a product decision — do not loosen casually.
- **Two tag-value systems**: `TagValue` (predefined dictionary) is independent from `TagGroupTag.TagValue` (per-association value in `idx_group_tag_val`).
- **WebUI API contract**: handlers answer `{ok, msg, ...extra}` via `respondOK`/`respondErr` (HTTP 400 on error). Service failures go through `respondServiceErr`, which maps `serr.NotFound`/`serr.Conflict`/`serr.Invalid` to 404/409/400 and anything else to 500 — a service wraps its own wording with `serr.NotFoundf`/`Conflictf`/`Invalidf`. `API.post`/`put` send `application/x-www-form-urlencoded` (use real `URLSearchParams` for repeatable keys) and return parsed JSON regardless of status — JS checks `data.ok`, not `try/catch`.
- **WebUI pages**: `handlers.Pages` is the single registry (template, route, sidebar entry); `main.go` parses templates from it, `RegisterRoutes` serves it, and `base.html` renders the sidebar from the injected `Nav`. Adding a page is one entry plus its template.
- **WebUI DELETE & wildcards**: `API.del` sends bodyless `DELETE`, so DELETE handlers must read `c.Query`/`c.Param` only (never `c.PostForm`). Gin `*path` wildcards include a leading `/` while `File.FilePath` is relative — strip it before lookup.
- **Adding a WebUI page**: register in 3 places — page slice in `cmd/webui/main.go`, route in `handlers.Server.RegisterRoutes`, and nav link in `cmd/webui/templates/base.html`. Recursive UI (tag tree) is rendered in JS because Alpine has no recursive templates.
