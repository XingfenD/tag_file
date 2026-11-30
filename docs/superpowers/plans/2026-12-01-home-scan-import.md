# Home Scan & Import Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Move the scan/import card to the home console with the config group's collapse behaviour, and reduce the file page to a full-width file list.

**Architecture:** A new `scanImport` partial reuses the existing `configGroup` Alpine component and `config-group` CSS. The home page owns the scan/import state and refreshes `/api/stats` on success. The file page drops the card and its rail.

**Tech Stack:** Go html/template, Alpine.js, vanilla JS, Node test runner.

**Spec:** `docs/superpowers/specs/2026-12-01-home-scan-import-design.md`

## Global Constraints

- Keep the scan/import endpoints, labels and toast messages unchanged.
- `configGroup` keeps default-expanded behavior unless `startCollapsed` is passed.
- The config page's stored key and collapse behavior must not change.
- The file page must not render a section rail after this change.
- Bump `WebuiVersion` to `6.4.4` and add the changelog entry in the release task.

## Review Focus

- First paint on `/`: a default-collapsed card must not flash its form open before Alpine initializes.
- The nested `configGroup` must not break the parent `homePage` bindings for `scanDir`, `scanning`, `importing`, `importPath`.
- The import form must be reachable without an `x-ref` that belongs to the nested component.
- A successful scan must update the home stats; a failed scan must not.
- `/files` must remain usable without the scan card: refresh, batch AI, selection and sort still work.

---

### Task 1: Add `startCollapsed` to the collapse component

**Files:**
- Modify: `cmd/webui/static/js/core/components.js` (`configGroup.init`)
- Create: `tests/js/collapse.test.mjs`

**Interfaces:**
- `configGroup({ id, key, startCollapsed })` keeps `collapsed`, `toggle()`, and now treats `startCollapsed` as the default when no stored entry exists.

- [ ] **Step 1: Write the failing test**

`tests/js/collapse.test.mjs`:

```js
import test from 'node:test';
import assert from 'node:assert';
import { loadCore } from './helpers.mjs';

function configGroup(stored, cfg) {
  let initCb;
  const components = {};
  loadCore(['utils.js', 'components.js'], {
    Alpine: { data: (name, factory) => { components[name] = factory; } },
    document: { addEventListener: (evt, fn) => { if (evt === 'alpine:init') initCb = fn; } },
    localStorage: { getItem: () => stored, setItem: () => {} },
  });
  initCb();
  const obj = components.configGroup(cfg);
  obj.init();
  return obj;
}

test('configGroup falls back to startCollapsed when nothing is stored', () => {
  assert.equal(configGroup(null, { id: 'home-scan', startCollapsed: true }).collapsed, true);
  assert.equal(configGroup(null, { id: 'home-scan' }).collapsed, false);
});

test('configGroup lets a stored choice win over startCollapsed', () => {
  assert.equal(configGroup('{"home-scan":false}', { id: 'home-scan', startCollapsed: true }).collapsed, false);
  assert.equal(configGroup('{"home-scan":true}', { id: 'home-scan', startCollapsed: false }).collapsed, true);
});
```

- [ ] **Step 2: Run it to verify it fails**

Run: `node --test tests/js/collapse.test.mjs`
Expected: FAIL — `startCollapsed` is ignored.

- [ ] **Step 3: Implement the default**

In `configGroup.init`:

```js
init: function() {
  var stored = this.readMap()[cfg.id];
  this.collapsed = stored === undefined ? !!cfg.startCollapsed : !!stored;
}
```

- [ ] **Step 4: Run the test**

Run: `node --test tests/js/collapse.test.mjs`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add cmd/webui/static/js/core/components.js tests/js/collapse.test.mjs
git commit -m "feat(webui): let collapse cards start closed"
```

---

### Task 2: Add the card and logic to the home page

**Files:**
- Create: `cmd/webui/templates/partials/scan_import.html`
- Modify: `cmd/webui/main.go` (partial list)
- Modify: `cmd/webui/templates/home.html`
- Modify: `cmd/webui/static/js/pages/home/main.js`
- Test: `cmd/webui/responsive_test.go`

- [ ] **Step 1: Write the failing render test**

Add to `responsive_test.go`:

```go
// 扫描与导入归首页：卡片、两个表单和目录锚点都必须在首页渲染。
func TestHomeOwnsScanImport(t *testing.T) {
	doc := parseHTML(t, "home", renderPageContent(t, "home"))
	ids := map[string]*html.Node{}
	railTarget := false
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			for _, a := range n.Attr {
				if a.Key == "id" {
					ids[a.Val] = n
				}
				if a.Key == "data-target" && a.Val == "home-scan" {
					railTarget = true
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)

	if ids["home-scan"] == nil || !hasClass(ids["home-scan"], "config-group") {
		t.Error("home: #home-scan is missing or not a config-group card")
	}
	for _, id := range []string{"scan-form", "import-form"} {
		if ids[id] == nil {
			t.Errorf("home: missing #%s", id)
		}
	}
	if !railTarget {
		t.Error("home: section rail does not link to home-scan")
	}
}
```

Run: `go test ./cmd/webui/ -run TestHomeOwnsScanImport -count=1`
Expected: FAIL — no `home-scan`.

- [ ] **Step 2: Create the partial**

Create `cmd/webui/templates/partials/scan_import.html`:

```html
{{define "scanImport"}}
<div class="card config-group" id="home-scan" data-section
     x-data="configGroup({ id: 'home-scan', key: 'tagfile_home_scan_collapsed', startCollapsed: true })">
    <div class="config-group-head" @click="toggle()">
        <span class="config-group-arrow" x-html="collapsed ? iconHtml('chevron-right') : iconHtml('chevron-down')"></span>
        <h3 class="card-title">扫描与导入</h3>
    </div>
    <div class="config-group-body" x-cloak :class="{'is-collapsed': collapsed, 'clipping': clipBody}"
         :inert="collapsed"
         @transitionrun="clipBodyRun($event, $el)" @transitionend="clipBodyEnd($event, $el)"
         @transitioncancel="clipBody = false">
        <div class="config-group-inner">
            <form id="scan-form" class="form-row mt-md" @submit.prevent="submitScan()">
                <div class="form-group">
                    <input name="dir" x-model="scanDir" placeholder="留空为当前目录" class="input-w-xl">
                </div>
                <button type="submit" class="btn btn-primary" :disabled="scanning" x-text="scanning ? '扫描中...' : '扫描'"></button>
            </form>
            <form id="import-form" enctype="multipart/form-data" class="form-row mt-md" @submit.prevent="submitImport($el)">
                <div class="form-group">
                    <div class="toolbar">
                        <input type="text" name="path" id="import-path" x-model="importPath" placeholder="E:\path\to\file.pdf" class="input-w-xl">
                        <label class="btn btn-default cursor-pointer">
                            <input type="file" name="file" id="import-file" class="d-none" @change="onFilePicked">
                            浏览
                        </label>
                    </div>
                </div>
                <button type="submit" class="btn btn-primary" :disabled="importing" x-text="importing ? '导入中...' : '导入'"></button>
            </form>
        </div>
    </div>
</div>
{{end}}
```

Add `"templates/partials/scan_import.html"` to `partialTemplates` in `main.go`.

- [ ] **Step 3: Place it on the home page**

In `home.html`, add the rail item after `home-progress`, and insert
`{{template "scanImport"}}` between the `.stat-wide` panel and the
`#home-workflows` card. Change the 扫描目录 workflow link to
`href="#home-scan"`.

- [ ] **Step 4: Move the logic to `homePage()`**

In `home/main.js`:

- Extract the stats fetch into `refreshStats()` and call it from `init()`.
- Add `scanDir: ''`, `scanning: false`, `importing: false`, `importPath: ''`.
- Add `submitScan`, `onFilePicked`, `submitImport(form)` from `file/tree.js`.
- On success, call `this.refreshStats()` instead of `reloadTree()`.
- `submitImport` takes the form element and uses `new FormData(form)`.

- [ ] **Step 5: Run the test**

Run: `go test ./cmd/webui/ -run TestHomeOwnsScanImport -count=1`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add cmd/webui/templates/partials/scan_import.html cmd/webui/main.go cmd/webui/templates/home.html cmd/webui/static/js/pages/home/main.js cmd/webui/responsive_test.go
git commit -m "feat(webui): host scan and import on the home console"
```

---

### Task 3: Remove the card and rail from the file page

**Files:**
- Modify: `cmd/webui/templates/file.html`
- Modify: `cmd/webui/static/js/pages/file/tree.js`
- Test: `cmd/webui/responsive_test.go`

- [ ] **Step 1: Write the failing test**

Add to `responsive_test.go`:

```go
// 文件页只留文件列表：扫描/导入已归首页，单项目的目录也不再保留。
func TestFilePageHasNoScanOrRail(t *testing.T) {
	doc := parseHTML(t, "file", renderPageContent(t, "file"))
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if hasClass(n, "section-nav") {
				t.Error("file: single-section page must not render a section rail")
			}
			for _, a := range n.Attr {
				if a.Key == "id" && (a.Val == "scan-form" || a.Val == "import-form") {
					t.Errorf("file: %s moved to the home page", a.Val)
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
}
```

Also remove `"file"` from the page list in `TestSectionRailTargetsExist`.

Run: `go test ./cmd/webui/ -run 'TestFilePageHasNoScanOrRail|TestSectionRailTargetsExist' -count=1`
Expected: FAIL — the card and rail are still present.

- [ ] **Step 2: Reduce the template**

In `file.html`:

- Remove the scan/import card.
- Remove the `.split-layout page-layout` wrapper, the `sectionNav` call and the
  `.split-main` wrapper; keep the file-list card in a plain
  `<div x-data="fileTreePage()">`.
- Drop `data-section` from the list card.
- Change the empty-state hint to point at the home card.

- [ ] **Step 3: Remove the dead page state**

In `file/tree.js`, delete `scanDir`, `scanning`, `importing`, `importPath`,
`toolsOpen`, `toggleTools`, `submitScan`, `onFilePicked`, `submitImport`.
Keep `reloadTree`, selection, batch AI, filter and sort.

- [ ] **Step 4: Run the tests**

Run: `go test ./cmd/webui/ -run 'TestFilePageHasNoScanOrRail|TestSectionRailTargetsExist' -count=1`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add cmd/webui/templates/file.html cmd/webui/static/js/pages/file/tree.js cmd/webui/responsive_test.go
git commit -m "refactor(webui): keep the file page to the file list"
```

---

### Task 4: Release 6.4.4

**Files:**
- Modify: `cmd/webui/constant/version.go`
- Modify: `docs/CHANGELOG_webui.md`

- [ ] **Step 1: Bump and record**

`WebuiVersion = "6.4.4"`.

Changelog above `## [6.4.3]`:

```markdown
## [6.4.4] - 2026-12-01

### Changed / 变更

- The scan and import section moves to the home console, collapsing like a config group; the file page becomes a full-width file list.
- 扫描与导入移到首页控制台，按配置分组的方式折叠；文件页变为整宽文件列表。

```

- [ ] **Step 2: Commit**

```bash
git add cmd/webui/constant/version.go docs/CHANGELOG_webui.md
git commit -m "chore(webui): release 6.4.4 with home scan and import"
```

---

### Task 5: Verification

- [ ] `go test ./... -count=1`
- [ ] `node --test tests/js/*.test.mjs`
- [ ] `bash scripts/check_frontend.sh`
- [ ] Browser: `/` card starts collapsed, expands with the config animation, survives reload; scan/import refresh the stats; `/files` has no scan card or rail, and refresh/batch/selection still work.
