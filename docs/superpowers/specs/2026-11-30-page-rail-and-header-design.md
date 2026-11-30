# Page Rails and Rail-Width Header

## Intent

Every WebUI page gets a left rail that lists the page's sections. The sticky
page header stays visible, and as the page scrolls it narrows from the content
width down to the rail width, ending as a small card directly above the rail.
The tag and file-detail workbenches have no page-level scroll, so their title
sits permanently in the rail column's top cell.

## Goals

- One rail per content page: home, categories, files, review, search, tag
  groups. The tag page, config page and file detail already have functional
  rails and keep them.
- Scrollable pages: continuous width/padding/title-size interpolation, driven
  by `--header-progress` (0..1 over the header block's travel). The collapse
  completes exactly when the content top reaches the header's original top,
  i.e. after `header height + bottom margin`.
- Workbench pages (`/tags`, `/files/detail/*`): grid with the title in the
  top-left cell and the right panel spanning both rows, so the top-right has
  no empty strip.
- No rail means no width shrink; the width rule is scoped with
  `.main:has(.dir-sidebar)`.

## Non-goals

- No new page routes, no changes to API contracts.
- No change to tag/config/file-detail rail content.
- No new resize handles on pages that did not have one.

## Decisions

- **Header morph**: keep the header sticky and interpolate
  `width: calc(100% - (100% - var(--rail-w)) * var(--hp))`. The right edge
  moves left; the left edge stays aligned with the rail. Padding shrinks while
  the bottom margin grows by the same amount, so the header block's outer
  height is constant and the shrink cannot change the page's scroll height.
- **Rail component**: reuse `.dir-sidebar` as the panel shell. New rails are
  sticky section indexes built from a shared `sectionNav` partial and one
  Alpine `sectionNav` component.
- **Workbench layout**: `.split-layout.workbench-layout` becomes a CSS grid
  with columns `rail / 5px / 1fr` and rows `auto / 1fr`. The header occupies
  column 1 row 1, the rail column 1 row 2, the resize handle column 2 row 2,
  and the main panel columns 3 and rows 1–2. Drag logic is untouched.
- **Scroll source**: `.main` remains the only scroll container the progress
  binds to. Workbench pages carry no scroll-linked header, so
  `bindHeaderScroll` skips `.page-header--rail`.
- **Responsive**: rail default drops to 200px at ≤1024px; at ≤768px the width
  target becomes 100% (no width morph), the workbench grid falls back to the
  existing stacked column flow, and section rails are hidden like the config
  rail.

## Page section map

| Page | Rail | Targets |
|---|---|---|
| home | 页面目录 | `home-overview` 概览, `home-progress` 打标完成度, `home-workflows` 常用工作流 |
| category | 页面目录 | `category-add` 添加分类, `category-list` 分类列表 |
| file | 页面目录 | `file-import` 扫描与导入, `file-list` 文件列表 |
| review | 页面目录 | `ai-enqueue-card` 发起识别, `ai-task-card` 任务状态, `ai-sug-card` 待审建议 |
| search | 页面目录 | `search-conditions` 搜索条件, `search-results` 搜索结果 |
| file_groups | 页面目录 | `file-groups-add` 添加标签组, `file-groups-list` 标签组列表 |
| tag | existing 分类筛选 | unchanged |
| config | existing 配置目录 | unchanged |
| file_detail | existing 文件树 | unchanged |

## Behaviour details

- Rail links smooth-scroll to their target; `scroll-margin-top: 96px` keeps
  the target clear of the sticky header.
- An IntersectionObserver highlights the section currently in view.
- `config.css` keeps its rail-top sync:
  `top: calc(70px - 10px * var(--header-progress, 0))`. New section rails use
  the same offset.
- The progress range comes from `headerTravelRange(offsetHeight, marginBottom)`
  and is capped by the page's real scroll distance, so a short page finishes
  the collapse at its bottom.
- `--rail-w` resolves to `var(--dir-sidebar-w, 240px)`, so a resized rail also
  resizes the collapsed header.

## Testing

- Go template test: rendered rail pages have one `aside.dir-sidebar.section-nav`
  and every `data-target` resolves to an element with that `id`.
- Go template test: tag and file_detail render the title inside
  `.workbench-layout` with the main panel as a sibling.
- JS test: `sectionNav.jump` sets the active item and smooth-scrolls the
  target; `init` observes every target.
- JS test: `bindHeaderScroll` does not bind on a `.page-header--rail`.
- Gates: `go test ./... -count=1`, `make fe-check`, `make fe-test`.
