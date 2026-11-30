# Page Rails and Rail-Width Header — Implementation Plan

Design: `docs/superpowers/specs/2026-11-30-page-rail-and-header-design.md`.

Work on `feat/frontend-polish`. Commit after every task. Run
`node --test tests/js/*.test.mjs`, `go test ./cmd/webui/... -count=1` and
`bash scripts/check_frontend.sh` before each commit.

## Task 1 — Shared section rail primitive and the home rail

**Files**

- `cmd/webui/handlers/handlers.go`
- `cmd/webui/templates/partials/section_nav.html` (new)
- `cmd/webui/static/js/core/components.js`
- `cmd/webui/static/css/layout/layout.css`
- `cmd/webui/templates/home.html`
- `cmd/webui/responsive_test.go`
- `tests/js/section_nav.test.mjs` (new)

**1. Test first: rendered rails point at real sections**

Add to `cmd/webui/responsive_test.go`:

```go
// 页面目录的每个锚点都必须落在同一份渲染结果里的 id 上，否则点一下只是
// 改地址栏。railPages 随页面接入逐步扩展。
func TestSectionRailTargetsExist(t *testing.T) {
	for _, page := range []string{"home"} {
		out := renderPageContent(t, page)
		doc := parseHTML(t, page, out)

		rails := 0
		var targets []string
		ids := map[string]bool{}
		var walk func(*html.Node)
		walk = func(n *html.Node) {
			if n.Type == html.ElementNode {
				if n.Data == "aside" && hasClass(n, "section-nav") {
					rails++
				}
				for _, a := range n.Attr {
					switch {
					case a.Key == "id":
						ids[a.Val] = true
					case a.Key == "data-target" && n.Data == "a":
						targets = append(targets, a.Val)
					}
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
		}
		walk(doc)

		if rails != 1 {
			t.Errorf("%s: section rail count = %d, want 1", page, rails)
		}
		if len(targets) < 2 {
			t.Errorf("%s: section rail has %d links, want at least 2", page, len(targets))
		}
		for _, id := range targets {
			if !ids[id] {
				t.Errorf("%s: section link targets #%s, which the page does not render", page, id)
			}
		}
	}
}
```

Run it; it fails with `section rail count = 0`.

**2. `list` template func**

In `cmd/webui/handlers/handlers.go`:

```go
var FuncMap = template.FuncMap{
	"dict": dict,
	"list": list,
}

// list 收拢为切片，供 partial 传有序条目：{{template "x" (dict "Items" (list ...))}}。
func list(v ...any) []any { return v }
```

**3. Rail partial**

Create `cmd/webui/templates/partials/section_nav.html`:

```html
{{define "sectionNav"}}
<aside class="panel dir-sidebar section-nav" x-data="sectionNav()">
    <div class="dir-section-title">{{.Title}}</div>
    <nav class="section-nav-list">
        {{range .Items}}
        <a class="section-nav-item" :class="{ active: active === '{{.ID}}' }"
           href="#{{.ID}}" data-target="{{.ID}}" @click.prevent="jump('{{.ID}}')">{{.Label}}</a>
        {{end}}
    </nav>
</aside>
{{end}}
```

**4. Alpine component**

Append inside the existing `document.addEventListener('alpine:init', ...)`
callback in `cmd/webui/static/js/core/components.js`, before its closing `});`:

```js
  /* ── 页内目录 ──
     锚点在模板里静态列好，组件只负责滚到目标并反高点亮当前区块。
     IntersectionObserver 的顶部留出吸顶标题的高度。 */
  Alpine.data('sectionNav', function() {
    return {
      active: '',
      init: function() {
        var self = this;
        var links = this.$el.querySelectorAll('[data-target]');
        if (!('IntersectionObserver' in window)) return;
        this.observer = new IntersectionObserver(function(entries) {
          entries.forEach(function(en) {
            if (en.isIntersecting) self.active = en.target.id;
          });
        }, { rootMargin: '-80px 0px -65% 0px' });
        Array.prototype.forEach.call(links, function(a) {
          var el = document.getElementById(a.getAttribute('data-target'));
          if (el) self.observer.observe(el);
        });
      },
      jump: function(id) {
        var el = document.getElementById(id);
        if (!el) return;
        this.active = id;
        el.scrollIntoView({ behavior: 'smooth', block: 'start' });
      }
    };
  });
```

**5. Rail CSS**

In `cmd/webui/static/css/layout/layout.css`, after the `.dir-file-*` rules:

```css
  /* 页内目录：与配置目录同一块玻璃侧栏，吸顶跟随标题收缩。
     窄屏整页堆叠时目录没有落点，和配置目录一起隐藏。 */
  .section-nav {
    position: sticky;
    top: calc(70px - 10px * var(--header-progress, 0));
    align-self: flex-start;
  }
  .section-nav-list { display: flex; flex-direction: column; gap: 2px; padding: 10px 8px; }
  .section-nav-item {
    padding: 7px 12px; border-radius: var(--radius-sm);
    color: var(--ink); text-decoration: none;
    font-size: var(--text-sm);
    transition: background var(--transition), color var(--transition);
  }
  .section-nav-item:hover { background: var(--accent-bg); }
  .section-nav-item.active { background: var(--accent-bg); color: var(--accent); }
  .page-layout [data-section] { scroll-margin-top: 96px; }
```

In the existing `@media (max-width: 768px)` block add
`.section-nav { display: none; }`.

**6. Home rail**

`cmd/webui/templates/home.html`: replace

```html
<div x-data="homePage()">
    <div class="stats">
```

with

```html
<div class="split-layout page-layout" x-data="homePage()">
    {{template "sectionNav" (dict "Title" "页面目录" "Items" (list
        (dict "ID" "home-overview" "Label" "概览")
        (dict "ID" "home-progress" "Label" "打标完成度")
        (dict "ID" "home-workflows" "Label" "常用工作流")))}}
    <div class="split-main">
    <div class="stats" id="home-overview" data-section>
```

Add `id="home-progress" data-section` to the `.stat-wide` panel and
`id="home-workflows" data-section` to the 常用工作流 `.card`. Close the extra
`</div>` before the page script include.

**7. JS test**

`tests/js/section_nav.test.mjs`:

```js
import test from 'node:test';
import assert from 'node:assert';
import { loadCore } from './helpers.mjs';

function loadComponents(extra = {}) {
  let initCb;
  const components = {};
  const sandbox = loadCore(['components.js'], {
    document: { addEventListener: (evt, fn) => { if (evt === 'alpine:init') initCb = fn; } },
    Alpine: { data: (name, factory) => { components[name] = factory; } },
    IntersectionObserver: function(cb) {
      this.observe = () => {};
      this.disconnect = () => {};
      this.cb = cb;
    },
    ...extra,
  });
  initCb();
  return { sandbox, components };
}

test('sectionNav.jump activates the link and scrolls its target into view', () => {
  const calls = [];
  const target = { scrollIntoView: (opts) => calls.push(opts) };
  const { components } = loadComponents({
    document: {
      addEventListener: () => {},
      getElementById: (id) => (id === 'home-overview' ? target : null),
    },
  });

  const nav = components.sectionNav();
  nav.jump('home-overview');
  assert.equal(nav.active, 'home-overview');
  assert.deepEqual(calls, [{ behavior: 'smooth', block: 'start' }]);
});

test('sectionNav.init observes every rail target', () => {
  const observed = [];
  const links = [
    { getAttribute: () => 'home-overview' },
    { getAttribute: () => 'home-progress' },
  ];
  const { components } = loadComponents({
    document: {
      addEventListener: () => {},
      getElementById: () => ({}),
    },
    IntersectionObserver: function(cb) {
      this.observe = (el) => observed.push(el);
      this.cb = cb;
    },
  });

  const nav = components.sectionNav();
  nav.$el = { querySelectorAll: () => links };
  nav.init();
  assert.equal(observed.length, 2);
});
```

Note: `loadCore` spreads `stubs` last, so the `document` stub above replaces
the whole object; include `addEventListener` explicitly.

**8. Verify and commit**

`node --test tests/js/section_nav.test.mjs`, `go test ./cmd/webui/... -count=1`,
`bash scripts/check_frontend.sh`.

Commit: `feat(webui): add a page section rail and index the home page`

## Task 2 — Rails for categories, files, review and search

For each template, wrap the page body in
`<div class="split-layout page-layout" ...>` with the section rail as the first
child and the existing cards inside `<div class="split-main">`. Keep each
page's `x-data` on the split wrapper. Add `id` + `data-section` to the targets.

- `category.html`: rail 添加分类 `category-add` / 分类列表 `category-list`.
- `file.html`: 扫描与导入 `file-import` / 文件列表 `file-list`.
- `review.html`: existing ids `ai-enqueue-card`, `ai-task-card`, `ai-sug-card`;
  only add `data-section` to those cards.
- `search.html`: `search-conditions` on the first card, `search-results`
  already exists; add `data-section` to both.

Extend the test page list to
`{"home", "category", "file", "review", "search"}`.

Commit: `feat(webui): add section rails to the category, file, review and search pages`

## Task 3 — Rail for tag groups

`file_groups.html`: rail 添加标签组 `file-groups-add` / 标签组列表
`file-groups-list`; add the two ids with `data-section`. Extend the test list
with `file_groups`.

Commit: `feat(webui): add a section rail to the tag groups page`

## Task 4 — Header width morph

**Test first** in `tests/js/header_motion.test.mjs`:

```js
test('bindHeaderScroll leaves workbench rail headers alone', () => {
  const listeners = [];
  let wrote = false;
  const headerEl = { classList: { contains: (c) => c === 'page-header--rail' } };
  const mainEl = {
    scrollTop: 40,
    querySelector: () => headerEl,
    addEventListener: (evt, fn) => listeners.push(fn),
    style: { setProperty: () => { wrote = true; } },
  };
  loadSidebar({ document: { querySelector: (sel) => (sel === '.main' ? mainEl : null) } });
  assert.equal(listeners.length, 0);
  assert.equal(wrote, false);
});
```

**`sidebar.js`**: in `bindHeaderScroll`, after selecting the header:

```js
  if (!header) return;
  if (header.classList.contains('page-header--rail')) return;
```

**`layout.css`**: on `.page-header` add

```css
    --rail-w: var(--dir-sidebar-w, 240px);
```

and after the base rule:

```css
  /* 有目录的页面：标题随滚动从左收窄到目录栏宽度，落在目录正上方。
     100% 是 .main 的内容宽度，与目录左边缘同起点。 */
  .main:has(.dir-sidebar) .page-header:not(.page-header--rail) {
    width: calc(100% - (100% - var(--rail-w)) * var(--hp));
  }
```

Add `white-space: nowrap; overflow: hidden; text-overflow: ellipsis;` and a
fixed `line-height` to `.page-title`.

Keep the header's outer height constant: shrink vertical padding by 6px/4px
and grow `margin-bottom` by 10px. A shrinking in-flow header would otherwise
change the page's scroll height, and the scroll-driven width would feed back
into its own progress. `headerTravelRange(offsetHeight, marginBottom)` is the
progress range, so the collapse completes when the content top reaches the
header's original top. `headerScrollRange` caps it at the page's real scroll
distance, and `bindHeaderScroll` pins progress to 1 when `scrollTop` is within
1px of the bottom.

Media queries: `@media (max-width: 1024px)` → `.page-header { --rail-w: var(--dir-sidebar-w, 200px); }`;
`@media (max-width: 768px)` → `.page-header { --rail-w: 100%; }`.

Commit: `feat(webui): collapse the page header to the rail width on scroll`

## Task 5 — Workbench grid

**Test first** in `cmd/webui/responsive_test.go`:

```go
// 工作台的标题不在整页顶部，而是左栏第一格；右侧面板从第一行就铺满。
func TestWorkbenchRailHeader(t *testing.T) {
	for _, page := range []string{"tag", "file_detail"} {
		doc := parseHTML(t, page, renderPageContent(t, page))
		var layout *html.Node
		var walk func(*html.Node)
		walk = func(n *html.Node) {
			if n.Type == html.ElementNode && hasClass(n, "workbench-layout") {
				layout = n
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
		}
		walk(doc)
		if layout == nil {
			t.Fatalf("%s: no .workbench-layout", page)
		}
		header, main := false, false
		for c := layout.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode {
				continue
			}
			if hasClass(c, "page-header") && hasClass(c, "page-header--rail") {
				header = true
			}
			if hasClass(c, "split-main") || hasClass(c, "detail-main") {
				main = true
			}
		}
		if !header || !main {
			t.Errorf("%s: rail header=%v main=%v, want both direct children", page, header, main)
		}
	}
}
```

Templates: move the `<div class="page-header">` inside the
`detail-layout` wrapper for `tag.html` and `file_detail.html`, add
`page-header--rail` and `workbench-layout` to the wrapper.

`layout.css`, after the `.detail-layout` rules:

```css
  /* 工作台：标题占左栏顶部一格，右面板跨两行，右上角不留空洞。
     列宽仍由 --dir-sidebar-w 决定，拖拽把手只是换了网格列。 */
  .split-layout.workbench-layout {
    display: grid;
    grid-template-columns: var(--dir-sidebar-w, 240px) 5px minmax(0, 1fr);
    grid-template-rows: auto minmax(0, 1fr);
    column-gap: 12px;
    row-gap: 0;
    align-items: stretch;
  }
  .workbench-layout > .page-header--rail {
    grid-column: 1; grid-row: 1;
    position: static;
    width: auto;
    margin: 0 0 12px;
    padding: 10px 14px;
  }
  .workbench-layout > .page-header--rail .page-title { font-size: var(--text-lg); }
  .workbench-layout > .dir-sidebar { grid-column: 1; grid-row: 2; width: auto; min-height: 0; }
  .workbench-layout > .dir-resize { grid-column: 2; grid-row: 2; margin: 0; }
  .workbench-layout > .split-main,
  .workbench-layout > .detail-main { grid-column: 3; grid-row: 1 / -1; }
```

In `@media (max-width: 768px)` add:

```css
    .split-layout.workbench-layout { display: flex; flex-direction: column; }
```

Commit: `feat(webui): seat the workbench title in the rail column`

## Task 6 — Version and changelog

`cmd/webui/constant/version.go`: `WebuiVersion = "6.4.0"`.

`docs/CHANGELOG_webui.md`, above `## [6.3.1]`:

```
## [6.4.0] - 2026-11-30

### Added / 新增

- Every page now has a section-directory rail; the sticky header narrows to the rail width as the page scrolls, and the tag and file-detail workbenches seat the title in the rail column so the main panel starts at the top.
- 每个页面新增页内目录栏；吸顶标题随滚动收窄到目录栏宽度，标签页与文件详情工作台把标题放进目录栏顶部，主面板从顶部铺满。

```

Commit: `docs(webui): release 6.4.0 with page rails`

## Task 7 — Verification

```bash
go test ./... -count=1
make fe-check
node --test tests/js/*.test.mjs
```

Report pass counts. Do not deploy unless asked.
