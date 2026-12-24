# Changelog (Web UI) / 更新日志 (Web UI)

tagfile 项目 Web 界面的版本变更记录。格式参考 [Keep a Changelog](https://keepachangelog.com)。

## [7.0.4] - 2026-12-24

### Changed / 变更

- Converge non-tag autocomplete inputs into a shared `autocompleteField` component, adding directory suggestions to scan forms and tag preset values to the search builder.
- 将非标签联想输入收敛到通用 `autocompleteField` 组件，为扫描表单补齐目录建议，并为搜索构建器的标签值条件联动标签预设值。

### Fixed / 修复

- Ignore IME composition keys in global shortcuts and keep bare-Enter dismissal scoped to `autocompleteField`, so Escape during composition keeps the list open and the command palette survives an empty-result Enter.
- 全局快捷键忽略输入法组合按键，且无高亮 Enter 仅关闭联想框，组合期间 Esc 不再收起列表、空结果命令面板不再被 Enter 误关。

- Harden the shared autocomplete field for IME composition, bare Enter dismissal with late-result suppression, highlight scrolling, teardown of in-flight loads, directory-only dot expansion, and accessible labeling.
- 加固通用联想框：输入法组合期间跳过键盘处理、无高亮 Enter 关闭并抑制迟到结果重开、高亮项滚动入视野、销毁时失效在途加载、点号展开仅限目录字段，并补齐标签与列表无障碍名称。

### Fixed / 修复

- Harden `autocompleteField` for IME composition, bare Enter dismissal without blocking form submit, late source results after dismissal/destroy, keyboard highlight scrolling, directory-only dot expansion, and combobox/listbox accessibility.
- 加固 `autocompleteField`：跳过输入法组合期间的键盘处理，无高亮 Enter 关闭列表且不拦截表单提交，屏蔽关闭/销毁后的迟到结果，键盘高亮自动滚动可见，`.` 展开仅限目录联想，并补全 combobox/listbox 无障碍名称。

## [7.0.3] - 2026-12-20

### Fixed / 修复

- Reload the tag list for the current category when a drag move resolves during a category load, instead of moving the stale tree and stranding the loading state.
- 拖拽移动在分类加载期间返回时改为重载当前分类，不再移动旧树并卡在加载态。

- Retry the flat-view tag index after a failed load: failures keep the sentinel distinct from an empty tag list and are not cached.
- 平铺视图全量索引加载失败后不再缓存空结果并与成功空表区分，下次刷新会重试。

- Settle the category sidebar loading state only from the latest category reload and skip category requests once the page is destroyed.
- 分类侧栏加载态仅由最新一次分类重载收尾，页面销毁后不再发起分类请求。

- Apply tag list responses in order: update depth limits and category counts only after validation, scope preset-value requests to the current view, clear stale trees on search, and ignore category reloads after page destroy.
- 标签页仅在校验通过后应用响应中的深度上限与分类计数，预设值只请求当前视图的 ID，搜索时清除旧树，页面销毁后忽略迟到的分类加载。

- Keep only the latest category reload response applied and clear the sidebar loading state from that latest request, while initial load no longer clears the tag list loading flag.
- 仅应用最新的分类重载响应并由该请求结束侧栏加载态，初始加载不再提前清除标签列表的加载态。

- Publish search query limits from `/api/search/schema` for the builder to read and reject oversized `/api/search` request bodies.
- 通过 `/api/search/schema` 下发搜索条件上限供构建器读取，并拒绝超大的 `/api/search` 请求体。

- Fix the flat tag table's parent column lookup and send only changed fields when saving descriptions, drag moves, and tag edits.
- 修正平铺标签表的父标签列取值，描述编辑、拖拽移动和标签编辑只提交实际变更的字段。

- Share an in-flight `/api/stats` request between the nav badge and home page so one SSE event triggers a single refresh.
- 导航徽章与首页共享在途 `/api/stats` 请求，一次 SSE 事件只刷新一次。

- Send `X-Content-Type-Options: nosniff` on raw file responses and a strict no-script CSP for HTML/SVG/XML and unknown-extension files.
- 原图响应统一加 `X-Content-Type-Options: nosniff`，HTML/SVG/XML 及未知扩展名文件额外加严格禁止脚本的 CSP。

- Report a failed category reload instead of silently emptying the sidebar, trim tag form fields before submitting, and refuse whitespace-only tag names.
- 分类加载失败时播报错误并保留侧栏列表，标签表单提交前裁剪前后空白并拒绝纯空白名称。

- Announce an AI enqueue that queued nothing as info, and guard task raw-text loads with their own per-task busy key.
- AI 入队全部被跳过时改用 info 提示，任务原文加载使用独立的任务级忙碌键防止重复点击。

- Name the updated tag or category from the saved row, so a description-only update no longer reports an empty name.
- 标签/分类更新成功消息改用保存后的实体名，只改描述时不再显示空名。

- Keep the requested category filter when the tag list is searched by keyword, and stop labelling other categories' hits with that category name.
- 标签列表带关键字搜索时保留分类过滤，不再把其它分类的命中贴上请求里的分类名。

- Report a malformed upload as a request error instead of falling back to path import.
- 上传文件解析失败时按请求错误返回，不再回落到路径导入。

- Clamp an out-of-range page to page 1 when a list is empty, so pagination no longer advertises previous and next pages that cannot exist.
- 列表为空时把越界页码夹到第 1 页，分页不再同时给出不存在的上一页与下一页。

### Changed / 变更

- Reuse the in-flight or loaded full tag index across flat-view refreshes and invalidate it after tag writes.
- 平铺视图多次刷新复用同一份在途或已加载的全量标签索引，标签写入后失效重取。

- Skip grouped category counting for the all=1 flat autocomplete listing, which does not use category counts.
- 全量自动补全的 flat all=1 列表不再统计各分类标签数，该响应不携带分类计数。

- Centralize the tag page's paginated list, flat full-tag index, sidebar counts and preset-value loading with shared request sequencing and destroy invalidation, preserving endpoint shapes and the safe all-tags fallback.
- 将标签页的分页列表、平铺全量索引、侧栏计数与预设值加载收进独立数据源，统一请求序号与销毁失效，保留接口查询形态与全量标签安全降级。

- Move keyed tree DOM reconciliation, row and toggle construction, and collapse class syncing into a dedicated tree renderer while keeping node reuse across parents and drag integration.
- 将按 ID 复用的树节点协调、行与折叠控件构建及折叠类名同步移入独立树渲染器，保留跨父级节点复用与拖拽集成。

- Extract the tag page's tree lookups, depth-capped paths, flattening, counts and local move into a standalone tree model, and apply the tree endpoint's depth limit to local moves.
- 将标签页的树查找、深度截断路径、展平、计数与本地移动抽成独立树模型，本地移动沿用树接口下发的深度上限。

- Publish search pagination defaults and the random-recommend exclude cap from API responses, and name cache lifetimes, SSE retry, and frontend polling/animation/unit thresholds.
- 通过接口下发搜索分页默认值与随机推荐已看上限，并将缓存时长、SSE 重连及前端轮询/动画/单位阈值改为具名常量。

- Square the active-category highlight on the tag page while keeping the right accent bar and soft inner glow.
- 标签页分类选中态改为直角整行高亮，保留右侧强调竖条与柔和内发光。

- Take `parent_tag_id` on tag writes (omitted keeps the current parent, `0` moves the tag to root) and return `parent_id` on tag rows; the tag page submits ids for drag, inline add, quick add and the edit modal, and refuses a typed parent name that was never picked instead of silently moving the tag to root.
- 标签写接口改收 `parent_tag_id`（省略保持当前父级，`0` 移到根），标签行返回 `parent_id`；标签页的拖拽、行内新建、快速添加与编辑弹窗统一提交 id，手打父标签名而未选中时直接报错，不再静默移到根。

- Let the suggestion edit modal pin an existing tag by id (`final_tag_id`), so approving a suggestion whose tag name repeats under several parents files it against the picked tag; suggestion rows now carry `final_tag_id`.
- 建议编辑弹窗可按 id 指定已有标签（`final_tag_id`），标签名跨父级重复时通过后按所选标签入库；建议行新增 `final_tag_id`。

- Answer 404 on `/api/tags/values` when the tag id does not exist, matching the add and remove endpoints.
- `/api/tags/values` 在标签 id 不存在时返回 404，与新增、删除接口一致。

- Rename the leftover `self3` alias in the search query builder.
- 搜索查询构建器中遗留的 `self3` 变量改名。

- Resolve the tag list loader spec per load instead of rewriting a shared one, so a response landing after a view switch no longer settles under the new view's keys.
- 标签列表 loader 的 spec 改为每次加载解析一份，不再原地改写共享对象，避免视图切换后落地的响应按新视图的键位收尾。

- Fingerprint the whole file-detail payload with `JSON.stringify` instead of hand-joining about 25 fields with `|`.
- 文件详情改用整份 payload 的 `JSON.stringify` 作为指纹，不再手工用 `|` 拼接约 25 个字段。

## [7.0.2] - 2026-12-18

### Fixed / 修复

- Guard stale and concurrent requests across search, detail, directory tree, tag, home, and recommend pages; retry failed lazy directories, filter lazy rows by the active view, fall back to polling on EventSource errors, and reuse one lightbox instance with video cleanup.
- 为搜索、详情、目录树、标签、首页与推荐页补充过期/并发请求守卫，失败懒加载目录可重试，懒加载行服从当前筛选，EventSource 出错回退轮询，并复用单个 lightbox 实例且关闭时清理视频。

- Retry failed AI schema loads, keep explicit zero review counts, harden size formatting and session storage reads, highlight confirm names with «» delimiters, and keep Esc/Ctrl+K overlay layering and palette Tab behavior separate.
- AI schema 加载失败后可重试，保留审核成功的零计数，加固尺寸格式化与 sessionStorage 读取，确认框实体名统一用 «» 高亮，并修正 Esc/Ctrl+K 弹窗分层与命令面板 Tab 行为。

- Hold review row exit state until refresh settles, and resolve dynamic config card anchors with their `config-card-` prefix before Alpine binds the element id.
- 审核行退出态保持到刷新落地，并在 Alpine 绑定元素 id 前按 `config-card-` 前缀解析配置卡片锚点。

- Bound search-history DNF expansion by depth, term and row limits before allocating rows; dedupe, cache and restore lazy directory rows; disable recommend scope changes while loading, preserve recommend mode across file navigation and renames, and keep persisted recommend state consistent across refresh, empty results and failures.
- 在分配行前限制搜索历史 DNF 展开的深度、项数与行数；目录懒加载去重、缓存并在展开/重绘后恢复；推荐加载期间禁用范围切换，侧栏导航与重命名保留推荐模式，并在刷新、空结果与失败时保持推荐持久化状态一致。

## [7.0.1] - 2026-12-17

### Changed / 变更

- Move dialog focus handling for the command palette, confirm dialog, and form modal into a shared `dialogFocus` component, leaving stores responsible for state and callbacks.
- 将命令面板、确认弹窗与表单弹窗的焦点管理移入共享的 `dialogFocus` 组件，Store 只保留状态与回调。

- Replace cross-component DOM lookups with page `$refs`, an explicit directory tree connect interface with ordered navigation paths, and `aria-controls` sidebar resizers.
- 页面内元素改用 `$refs`，目录树通过显式 connect 接口提供能力并在内部记录有序导航路径，侧栏缩放器改用 `aria-controls` 关联目标。

- Close active dropdowns through local `dropdown-close` events instead of looking up Alpine component instances.
- 全局下拉关闭改为派发局部 `dropdown-close` 事件，不再反查 Alpine 组件实例。

- Track directory tree replacements in Alpine, update file statuses in place, and derive the filtered empty state during rendering.
- 目录树通过 Alpine 追踪整树替换，局部更新文件状态，并在渲染时判断筛选结果是否为空。

- Keep search page schema in reactive Alpine state instead of module globals, and resolve operator labels in stored history summaries.
- 搜索页 schema 改用 Alpine 响应式状态而非模块全局变量，并确保历史记录摘要正确解析操作符文案。

## [7.0.0] - 2026-12-17

### Changed / 变更

- Load PhotoSwipe CSS/lightbox script and scrollspy only on the pages that use them, and consolidate duplicated form and button selectors.
- 仅在使用页面加载 PhotoSwipe CSS、lightbox 脚本与 scrollspy，并合并 forms/buttons 中重复的选择器。

- Move sidebar boot, drawer handling, and theme toggle binding out of `base.html` into core scripts, and use shared focus-ring tokens in cards and layout.
- 将侧栏首屏恢复、抽屉交互与主题切换绑定从 `base.html` 移入核心脚本，并让卡片与布局复用统一焦点环 token。

- Mount JS page suites against real rendered page fixtures in jsdom with the vendored Alpine, removing `mountAlpine` and the hand-written fake DOMs.
- JS 页面测试套件统一改为 jsdom 配合仓库内 vendored Alpine 挂载真实页面夹具，移除 `mountAlpine` 与手写假 DOM。

- Removed the unused modal close helper, unreachable modal validation branch, dead loader catch paths, and stale `warnMsg` options.
- 移除未使用的模态关闭辅助方法、不可达的模态校验分支、不可达的列表加载 catch 路径及失效的 `warnMsg` 配置。

- Use `map[string]any` for the nested metadata object in the `/api/meta` response.
- `/api/meta` 响应中嵌套的元数据对象统一使用 `map[string]any`。

- Route AI task retry and refine through `/api/ai/tasks/:id/...` and send the search request as a JSON body instead of a JSON string inside a form field.
- AI 任务重试与重新整理改用 `/api/ai/tasks/:id/...` 路径参数，搜索请求改为 JSON 请求体而非塞进表单字段的 JSON 字符串。

- Save config groups from the parsed form map instead of merging multipart fields separately.
- 配置分组保存直接读取解析后的表单 map，不再单独合并 multipart 字段。

- Reuse tag tree nodes by ID across drag moves, edits, and refreshes, and update only affected rows.
- 标签树在拖拽、编辑和刷新时按 ID 复用节点，仅更新受影响的行。

- Keep module-internal state (AI schema cache, event hubs, modal focus stack, search schema and row sequence, config rule checkers, media extension tables, header scroll helpers) inside closures, leaving only the shared functions on the global scope.
- 将模块内部状态（AI schema 缓存、事件 hub、弹窗焦点栈、搜索 schema 与行序号、配置规则校验表、媒体扩展名表、顶栏滚动辅助函数）收进闭包，全局只保留共享函数。

- Route optional uint parsing through helpers that emit their own invalid-parameter response, and normalise the duplicated invalid-ID wording.
- 可选 uint 参数解析统一走自带错误响应的 helper，并统一重复的无效 ID 文案。

- Expose template-derived values as getters and move progress arithmetic out of template style bindings.
- 模板派生值统一改为 getter，并把进度条算术从模板样式绑定移入 JS。

- Reuse the toast z-index token for the drag preview and tokenise the sidebar white overlays.
- 拖拽预览复用 toast 层级 token，侧栏白色叠加值收敛为 token。

### Removed / 移除

- Dropped the vendored SortableJS dependency after replacing the tag tree drag behavior with the Pointer Events engine.
- 移除随包分发的 SortableJS 依赖，标签树拖拽已由 Pointer Events 引擎接管。

### Fixed / 修复

- Skip updates when dropping a tag on its current parent and clear stale collapse state when a branch becomes a leaf.
- 标签拖回当前父级时跳过更新，节点失去全部子标签时清除失效的折叠状态。

## [6.16.68] - 2026-12-16

### Changed / 变更

- Replaced inline JS expressions passed through template `dict` arguments with `data-*` attributes and Alpine components for select menus, tag search, thumbnails, inline edit, review actions, suggestion diff cells, sorting, scan/import cards, and pager.
- 将模板 `dict` 拼接的内联 JS 表达式改为 `data-*` 属性与 Alpine 组件，覆盖下拉菜单、标签搜索、缩略图、行内编辑、审核操作、建议差异单元格、排序、扫描导入卡片与分页。

### Fixed / 修复

- Fixed empty-pagination protection in the pager and released component Alpine effects on destroy.
- 修复分页空数据保护，并在组件销毁时释放 Alpine effect。

## [6.16.67] - 2026-12-16

### Changed / 变更

- Replaced remaining `x-html` bindings and HTML string builders in the directory tree and tag tree with declarative templates and DOM APIs, removing `escHtml`, `iconHtml`, and `fileThumbHtml`.
- 将剩余 `x-html` 绑定及目录树、标签树的手拼 HTML 全部改为声明式模板与 DOM API，移除 `escHtml`、`iconHtml` 与 `fileThumbHtml`。

- Standardized `selectMenuField` and `tagSearchField` template bindings and extracted inline select option builders into named JS methods.
- 统一 `selectMenuField` 与 `tagSearchField` 的模板绑定接口，并将内联下拉选项构造收敛为具名 JS 方法。

### Fixed / 修复

- Fixed missing attribute whitespace in `selectMenuField`, stale tag path metadata after dragging tag tree nodes, unescaped file detail `href` in the directory tree, and broken collapse arrow rotation transitions.
- 修复 `selectMenuField` 缺少属性空格、拖拽标签树节点后路径元数据过期、目录树文件详情链接未转义以及折叠箭头旋转过渡失效的问题。

- Fixed review page thumbnails falling back to generic file icons when media extension lists had not been fetched yet.
- 修复审核页在媒体扩展名列表尚未拉取时缩略图回退为通用文件图标的问题。

## [6.16.66] - 2026-12-16

### Changed / 变更

- Replaced SortableJS on the tag tree with a delegated Pointer Events drag engine and highlighted cross-category hover targets with `--danger`.
- 标签树拖拽由 SortableJS 替换为单容器委托的 Pointer Events 引擎，跨分类悬停目标以 `--danger` 红框高亮并拦截落点。

### Fixed / 修复

- Anchored the tag page's tree/flat toggle to the left of the toolbar so toggling collapse/expand buttons no longer shifts its position.
- 固定标签页「树形 / 平铺」切换按钮在工具栏左侧，切换视图显隐折叠/展开按钮时不再发生位置跳变。

- Fixed the zero-height indeterminate checkbox bar and bound the indeterminate state to the review page's select-all checkbox.
- 修复复选框半选态横条高度为 0 不可见的问题，并为审核页顶部「全选」复选框绑定半选态。

## [6.16.65] - 2026-12-16

### Fixed / 修复

- Rendered the indeterminate checkbox state with an accent background and horizontal bar.
- 补全复选框半选态样式，显示强调底色与横条标记。

## [6.16.64] - 2026-12-16

### Changed / 变更

- Removed an unused WebUI test helper and an unused JS test import.
- 移除无调用的 WebUI 测试辅助函数与未使用的 JS 测试导入。

## [6.16.63] - 2026-12-16

### Changed / 变更

- Removed historical wording from WebUI test names and deleted stale or duplicated comments.
- 移除 WebUI 测试名中的历史措辞，并删除过期或重复的注释。

## [6.16.62] - 2026-12-16

### Changed / 变更

- Removed the exact Chinese badge copy assertion and stale WebUI comments that contradicted current behavior.
- 移除精确中文徽章文案断言及与当前行为不符的过期 WebUI 注释。

## [6.16.61] - 2026-12-16

### Changed / 变更

- Cleaned up brittle WebUI test assertions and removed stale or oversized comments from templates, styles, and scripts.
- 清理 WebUI 测试中的脆弱断言，并移除模板、样式和脚本中的过期或超长注释。

## [6.16.60] - 2026-12-15

### Changed / 变更

- Added a duration scale (`--dur-1`..`--dur-4`, `--dur-loop`) and migrated CSS animation/transition timings, view-transition duration, and coupled toast/review JS waits onto it.
- 建立时长刻度（`--dur-1`..`--dur-4`、`--dur-loop`），CSS 动效、主题揭示与耦合的 Toast / 审核行退场等待统一切换到刻度 token。

## [6.16.59] - 2026-12-15

### Changed / 变更

- Aligned animation durations with their roles: tightened stat-card stagger, made page headers visible without animation, unified tree expansion and modal transition clocks, and shortened toast entrance.
- 按用途校准动画时长：收紧统计卡交错延迟、页头默认可见、统一树展开与弹窗过渡时钟、缩短 Toast 入场。

## [6.16.58] - 2026-12-15

### Fixed / 修复

- Removed the stale `shiftHeld` state on review suggestion checkboxes by reading `shiftKey` directly from the click event.
- 审核建议复选框改为直接读取点击事件的 `shiftKey`，移除会残留的 `shiftHeld` 状态。

## [6.16.57] - 2026-12-15

### Fixed / 修复

- Search conditions are only flagged after submitting the search, and invalid styling now outlines only the value input instead of the whole row.
- 搜索条件改为点击搜索后才标记不合法，且只描红取值输入框而非整行。

## [6.16.56] - 2026-12-15

### Changed / 变更

- Search page starts with an empty condition group, and incomplete rows are only highlighted without inline or toast warning copy.
- 搜索页默认不预置条件行，不完整条件行仅保留标红，不再显示文字或 toast 提示。

## [6.16.55] - 2026-12-15

### Changed / 变更

- Demoted the per-group config save to a secondary action that is disabled until the group is dirty, leaving the sticky dirty bar as the only primary save action.
- 配置分组内保存降为次按钮并在分组未修改时禁用，底部脏条保留唯一主保存入口。

## [6.16.54] - 2026-12-15

### Fixed / 修复

- Scoped config field error borders to single-value controls so only the invalid list row is highlighted, and removed duplicate group/header/sidebar invalid warning chrome.
- 配置字段错误边框只作用于单值控件，列表字段只标红出错行，并移除分组标题、页脚与目录中的重复红色告警。

## [6.16.53] - 2026-12-15

### Changed / 变更

- Polished workflow details: workspace-relative import placeholder, config and files filter empty states, highlighted incomplete search rows, aligned tag tree editing with the flat view, origin-aware detail back links, and a softer review task delete button.
- 补齐工作流细节：导入示例改为工作区相对路径、配置页与文件页筛选空态、搜索不完整条件标红提示、标签树编辑能力对齐平铺视图、详情页返回保留来源、审核任务删除改为柔和样式。

## [6.16.52] - 2026-12-15

### Changed / 变更

- Shared request-sequence guards, resilient storage read/write helpers and the file/detail sort-state mixin in core JS; the directory tree now drops superseded loads.
- 核心 JS 抽出请求序号守卫、容错存储读写与文件/详情页排序状态 mixin，目录树丢弃过期加载响应。

## [6.16.51] - 2026-12-15

### Fixed / 修复

- Skipped view transitions on theme toggle under `prefers-reduced-motion` and disabled the pulsing tree status dot animation in reduced-motion mode.
- 在 `prefers-reduced-motion` 下跳过主题切换的 view transition，并关闭树状态点的脉冲动画。

## [6.16.50] - 2026-12-15

### Fixed / 修复

- Hardened toast stack eviction, paused timers on keyboard focus, shared enter/leave timings with CSS, and switched error toasts to assertive announcements.
- 修复 Toast 堆叠超限逐出、键盘聚焦暂停计时、入退场时长与 CSS 同源，并将错误 Toast 改为 assertive 播报。

## [6.16.49] - 2026-12-15

### Changed / 变更

- Consolidated review decision buttons and the scan/import card state across review, file detail, home and files pages; the empty files page embeds the scan card.
- 审核决策按钮与扫描/导入卡片/状态在审核、详情、首页和文件页之间共享收敛，文件页空态内嵌扫描导入卡片。

## [6.16.48] - 2026-12-15

### Changed / 变更

- Converged the type scale to 10/11/12/14/16/20/28/40 with a 14px root, migrated all padding/margin/gap values to spacing tokens, and filled token gaps for elevation, info/danger semantics, weights, line heights, tracking and JS runtime defaults.
- 字号阶梯收敛为 10/11/12/14/16/20/28/40 并以 14px 为根字号，padding/margin/gap 全部迁入间距 token，并补齐 elevation、info/danger 语义、字重、行高、字距及 JS 运行时 token 默认值。

## [6.16.47] - 2026-12-15

### Fixed / 修复

- Dragging a tag now updates its parent and paths locally without reloading or rebuilding the whole tag tree; the fallback layer mounts on `body` with a floating shadow while the original slot keeps a faded ghost, and the cancel drop zone is removed.
- 拖拽标签后改为本地更新父级与路径，不再整份重载和重建标签树；拖拽副本挂到 `body` 并带悬浮阴影，原位置保留淡化占位虚影，同时移除“拖到这里取消移动”落区。

## [6.16.46] - 2026-12-15

### Fixed / 修复

- Unified async action guards behind `withBusy` across file, tag, review, config, home, modal and inline-edit flows so repeated clicks and keyboard shortcuts cannot submit while a request is in flight.
- 文件、标签、审核、配置、首页、弹窗与行内编辑的异步动作统一由 `withBusy` 守卫，重复点击与快捷键不会在请求在途时再次提交。

## [6.16.45] - 2026-12-15

### Changed / 变更

- Unified the file, review and tag page toolbars on `.card-header` + `.toolbar`; selection counts render as `.count` pills inside the action button and the review page totals sit beside the card title.
- 文件、审核与标签三页工具条统一为 `.card-header` + `.toolbar`；选中数改为动作按钮内的 `.count` 胶囊，审核页的本页规模计数移到卡片标题旁。

## [6.16.44] - 2026-12-14

### Changed / 变更

- Progress bars animate `transform: scaleX()` instead of `width`, sidebar resizing writes the width variable at most once per frame, and the three `transition: all` sites list their properties explicitly.
- 进度条改用 `transform: scaleX()` 动画，侧栏拖拽每帧最多写一次宽度变量，三处 `transition: all` 改为显式列出属性。

## [6.16.43] - 2026-12-14

### Changed / 变更

- Detail-page tag refreshes now dim the panel while in flight, discard late responses with a content sequence, skip silent refreshes during the swap and toast failures; AI review keeps its buttons disabled until the refresh lands.
- 详情页标签区刷新期间压暗面板，并用内容序号丢弃迟到响应；刷新在途时跳过静默刷新，失败时播报；AI 审批按钮保持禁用直到刷新完成。

## [6.16.42] - 2026-12-14

### Fixed / 修复

- `API.get` now parses the response envelope on every status, so 4xx/5xx responses keep the server `msg` instead of collapsing into a network error.
- `API.get` 收到响应后统一解析信封，4xx/5xx 保留服务端 `msg`，不再被降级成网络错误。

- Sidebar counts, tag value choices, directory suggestions, search schema, config group refresh, nav stats and home stats now surface failures (config group refresh also stopped returning before its update loop).
- 侧栏计数、标签预设值、目录联想、搜索类型、配置分组刷新、导航统计与首页统计在失败时给出反馈（配置分组刷新同时修正了在更新循环前提前返回的问题）。

## [6.16.41] - 2026-12-14

### Changed / 变更

- Tokenised the type and spacing scales (`--text-2xs`…`--text-3xl`, `--space-1`…`--space-8`) and folded the blur and border-radius outliers into tokens, so component sizes read from `core/variables.css` instead of literal px.
- 字号与间距阶梯收敛为 `--text-2xs`…`--text-3xl`、`--space-1`…`--space-8` 令牌，模糊与圆角离群值一并入档，组件尺寸改由 `core/variables.css` 统一供给。

### Fixed / 修复

- Added `--success-dim` / `--warning-dim` text tiers, moved solid button fills and the active pagination/segment states onto the `-dim` tiers, raised `--ink-muted` and the sidebar footer alpha, and dropped the `opacity` overlays that pulled muted text back under 4.5:1; every page now clears WCAG AA in both themes.
- 新增 `--success-dim` / `--warning-dim` 文字档，实底按钮与分页/分段激活态改用 `-dim` 档，提高 `--ink-muted` 与侧栏页脚透明度，并移除把弱化文字拉回 4.5:1 以下的 `opacity` 叠加；两套主题下所有页面均达 WCAG AA。

- Pinned the stacked directory rail to a fixed height and disabled `::details-content` height interpolation on narrow screens, so asynchronous tree expansion no longer shifts the main column (detail-page CLS at 700px 0.17–0.21 → 0).
- 窄屏堆叠时目录区定高并关闭 `::details-content` 高度插值，目录树异步展开不再推动主区（详情页 700px CLS 由 0.17–0.21 降至 0）。

- Theme toggle now plays the circular reveal in reverse when returning to light (the old snapshot collapses onto the button), and the toggle icon carries its own `view-transition-name` so its cross-fade and rotation run alongside the reveal instead of being hidden beneath the root snapshot.
- 主题切换切回浅色时圆形揭示反向播放（旧快照向按钮收拢），切换图标独立成 `view-transition-name` 快照单元，交叉淡入与旋转与圆形揭示同时进行，不再被 root 快照盖住。

## [6.16.40] - 2026-12-14

### Changed / 变更

- Split page-specific CSS into a dedicated `@layer pages` directory (`static/css/pages/{config,workbench,search,tag,review,file}.css`) loaded per page via `base.html`'s `styles` block, moved shared collapsible-card / info-tip / `[x-cloak]` rules into `card.css` / `notifications.css` / `base.css`, scoped `table.css` selectors under `.table-wrap`, and extended `fe-check` with bidirectional CSS asset checks.
- 拆分页面专属样式至独立 `@layer pages` 目录（`static/css/pages/{config,workbench,search,tag,review,file}.css`）并由 `base.html` 的 `styles` 块按页加载，共享折叠卡片、提示气泡与 `[x-cloak]` 分别归位至 `card.css` / `notifications.css` / `base.css`，`table.css` 裸元素选择器收敛至 `.table-wrap` 作用域，并为 `fe-check` 补齐 CSS 双向引用校验。

## [6.16.39] - 2026-12-14

### Fixed / 修复

- Tag page inline-add dropdowns (category select, parent-tag suggestions) were clipped by the panel's `overflow: hidden` because the shared `.dropdown` only opens downward; added an up-opening variant (`.dropdown--up` / `.select-menu--up` with a mirrored caret half-turn and entry offset) and applied it to both controls.
- 标签管理页「添加标签」的分类下拉与父标签联想此前只会向下展开，被贴底面板的 `overflow: hidden` 裁掉；新增上展变体（`.dropdown--up` / `.select-menu--up`，箭头半圈动画与入场位移同步镜像）并挂到这两个控件。

## [6.16.38] - 2026-12-14

### Fixed / 修复

- Fixed `/search` failing to initialize Alpine by moving `createListLoader` inside `searchPage` (page scripts run before `core/*.js`) and triggering reactive option updates once `/api/search/schema` resolves.
- 修复 `/search` 页面因顶层先于 `core/*.js` 调用 `createListLoader` 导致 Alpine 初始化崩溃的问题，并在 `/api/search/schema` 返回后响应式刷新下拉选项与文案。

## [6.16.37] - 2026-12-14

### Changed / 变更

- Unified section scroll-jump and dynamic anchor observation into `scrollToSection` + `sectionNav`, moved `configGroup` body transition-clipping listeners into JS with height-only filtering, and extracted the home stat card into a `statCard` partial.
- 将目录跳转与动态锚点观察统一收敛至 `scrollToSection` 与 `sectionNav`，把 `configGroup` 组体高度过渡裁剪监听移入 JS 并仅过滤高度属性，并抽离首页统计卡片为 `statCard` partial。

## [6.16.36] - 2026-12-11

### Fixed / 修复

- Entity chips wrap again: non-interactive `.tag--static` chips follow prose wrapping instead of inheriting the chip's `nowrap`, so long tag, category or value names no longer overflow the confirm modal or get clipped by a toast.
- 实体芯片恢复折行：非交互的 `.tag--static` 按正文语义换行，不再继承芯片的 `nowrap`，长标签/分类/值名不会再撑出确认弹窗或被 toast 裁掉。

## [6.16.35] - 2026-12-11

### Fixed / 修复

- Page headers keep their exact pre-refactor height: the glass surface's 1px border is kept only on the bottom edge, so the sticky title block does not grow a pixel taller or narrower.
- 页头高度回到重构前的精确值：玻璃表面的 1px 边框只保留在底边，吸顶标题块不再凭空高出一像素、内容区也不再窄两像素。

## [6.16.34] - 2026-12-11

### Changed / 变更

- Icon buttons, progress bars and the compact sort control now come from primitives: `.icon-btn` (sm/md/lg) covers the tab, category, secret-reveal, toast-close and tag-remove actions with one focus ring and disabled state, `.progress` (plus `--sm`) replaces both hand-rolled bars, and `.sort-ctl` merges the sort dropdown trigger with the order button.
- 图标按钮、进度条与紧凑排序控件收敛到原语：`.icon-btn`（sm/md/lg）承接页签、分类、密钥显隐、toast 关闭与标签删除动作，统一焦点环与禁用态；`.progress`（含 `--sm`）取代两条手写进度条；`.sort-ctl` 合并排序下拉触发器与升降序按钮。

## [6.16.33] - 2026-12-11

### Changed / 变更

- Rows, badges and tag chips now share `.row` / `.badge` / `.tag` primitives: tree rows, tag-tree rows, category items and section-nav items get one hover/active recipe, `.badge--sm` replaces the cross-file `.tab-badge`, the sidebar pending badge builds on `.badge--solid`, and entity chips become non-interactive `.tag--static` chips.
- 行、徽章与芯片收敛到 `.row` / `.badge` / `.tag` 原语：树行、标签树行、分类行与页内目录项共用同一套 hover/active 配方，`.badge--sm` 取代跨文件依赖的 `.tab-badge`，侧栏待审角标改挂 `.badge--solid`，实体芯片改为非交互的 `.tag--static`。

## [6.16.32] - 2026-12-11

### Changed / 变更

- Glass surfaces and popovers now come from `.glass` primitives across page headers, modals, dropdowns, tooltips, the sidebar toggle, the stage expand button, the dirty bar and skeleton cards; `.surface-card` covers the bordered-surface cards (workflow tiles, suggestion groups, search grid results), so those component files keep only layout differences.
- 玻璃表面与浮层统一改由 `.glass` 原语提供：页头、弹窗、下拉、气泡、侧栏开关、舞台放大按钮、脏字段提示条与骨架卡；新增 `.surface-card` 承载边框面卡（工作流入口、建议分组、搜索网格结果），组件文件只留布局差异。

## [6.16.31] - 2026-12-11

### Changed / 变更

- Shared CSS recipes now live in a `primitives` layer above `base`: new `.glass` / `.glass--strong|sm|flat|pop` primitives carry the panel surface, `.btn` takes its surface from `.glass`, the two button systems merge into one (`.decision-btn*` became `.btn--fixed` plus the shared variants), and the merged system shares one `:focus-visible` outline ring plus an explicit disabled state that decision buttons previously lacked.
- 共享 CSS 配方收敛到 `base` 之上的新 `primitives` 层：新增 `.glass` / `.glass--strong|sm|flat|pop` 承载面板表面，`.btn` 的表面改由 `.glass` 提供，两套按钮系统合并为一套（`.decision-btn*` 改为 `.btn--fixed` 加共享变体），合并后的按钮共用一套 `:focus-visible` outline 焦点环，并补上决策按钮此前缺失的显式禁用态。

## [6.16.30] - 2026-12-11

### Changed / 变更

- Keyboard focus no longer lands on invisible controls: table rows and tag-tree rows now reveal their action groups on `:focus-within` (not only on `:hover`), and `.btn` / `.segmented button` gained explicit focus rings — the outline-based ring for `.btn`, an inset ring for segments because the segmented container clips anything drawn outside its box.
- 键盘焦点不再落在隐形控件上：表格行与标签树行除悬停外，`:focus-within` 时同样显形操作列；`.btn` 与 `.segmented button` 补上统一焦点环——前者用 outline，后者因容器 `overflow: hidden` 会裁掉外描边，改用 inset 环（active 段换 on-accent 描边保住对比度）。

## [6.16.29] - 2026-12-09

### Changed / 变更

- Config fields now badge only required items (the grey 选填 badge and its style are gone), render the schema `unit` next to text/number inputs, and give secret fields a password reveal toggle; unsaved state is compared by saved payload (touching a field with an unchanged value, or reverting it, is not dirty), a sticky bottom bar counts truly dirty fields and offers serial save-all (`saveAllDirty`) over the previously scattered dirty dots and beforeunload guard.
- 配置页字段仅标注红色「必填」徽章（灰「选填」徽章与其样式删除）；text/number 控件按 schema 渲染 `unit` 单位后缀；密钥框新增显隐眼睛切换；未保存判定改为按保存形态比对内容（碰过没改、改回原值都不算脏，secret 非空输入才算改动），底部悬浮提示条统计真实脏字段数并提供串行「全部保存」，替代此前只有目录脏点与 beforeunload 拦截的分散信号。

## [6.16.28] - 2026-12-09

### Changed / 变更

- The tag tree's two drop zones now slide out of the card header only while a drag is in flight (`dragging` flips in Sortable's start/end), returning the first-screen space to the tree; zones stay in the DOM so hit-testing keeps working, and `min-height: 0` un-pins the column-flex item's content-based minimum that was swallowing the height interpolation.
- 标签树的两个拖拽区改为仅在拖拽进行中滑出（`dragging` 随 Sortable 起止翻转），首屏空间还给树；zone 元素常驻 DOM 保证命中判定，`min-height: 0` 解除 column flex item 最小内容尺寸对高度插值的锁死。

## [6.16.27] - 2026-12-09

### Added / 新增

- Approved or rejected suggestions slide their rows out for 180ms before the review list rebuilds, and tag tree collapse keeps subtrees in the DOM driven by a `.collapsed` class so it shares the file tree's height-interpolation transition.
- 审批通过/拒绝的建议行先播 180ms 滑出退场再重建列表；标签树折叠改为子树常驻 DOM、`.collapsed` 类驱动开合，与文件树共用高度插值过渡。

## [6.16.26] - 2026-12-09

### Added / 新增

- Home console subscribes to `/api/ai/events`: the first paint prints stats directly, later pushes refresh and count-up animate the numbers.
- 首页控制台订阅 `/api/ai/events`：首帧数字直出，后续推送刷新时统计数走 count-up 跳动。

## [6.16.25] - 2026-12-09

### Added / 新增

- Stage image entrance now adds a subtle `scale(0.985→1)` to the fade, and a glass pulse ring breathes at the stage center while media is still loading.
- 舞台图片入场在淡入基础上叠加 `scale(0.985→1)` 微缩放，媒体加载期间舞台中心有玻璃脉冲环呼吸。
- Theme toggle switches through `document.startViewTransition` with a circular reveal expanding from the toggle button, falling back to an instant swap where unsupported.
- 主题切换接入 `document.startViewTransition`，新主题从切换按钮位置圆形扩散，不支持的浏览器保持瞬时切换。

## [6.16.24] - 2026-12-09

### Fixed / 修复

- In the collapsed sidebar the pending-review badge no longer squeezes the nav icon: it shrinks to a zero-size in-flow box whose number is hidden, and an 8px dot drawn on a pseudo-element rides the icon's top-right corner, positioned by `calc()` from the `--nav-icon-size` / `--nav-dot` tokens. Collapse/expand interpolates every badge dimension and fades the dot in/out, so the dot never snaps position.
- 折叠侧栏的待审角标不再挤压导航图标：角标收成零尺寸盒留在流内、隐藏数字，由伪元素画一个 8px 圆点骑在图标右上角，偏移用 `calc()` 从 `--nav-icon-size` / `--nav-dot` 令牌推导；折叠/展开时角标各尺寸连续插值、圆点淡入淡出，不再跳变。数量仍可由悬停 title 读到。

## [6.16.23] - 2026-12-09

### Fixed / 修复

- Card reveal animations (`revealUp` family) now use a visible base with `backwards` fill instead of `forwards`, so the finished animation no longer locks `transform: translateY(0)` over `:hover` and per-card composite layers; non-clickable container cards keep only a border brighten on hover while `.stat-card` / `.workflow-card` retain their lift.
- 卡片入场动画（revealUp 家族）改为默认可见加 `backwards` 填充，不再以 `forwards` 终帧锁死 `:hover` 位移与每卡常驻合成层；普通容器卡 hover 仅边框微亮，上浮位移留给 `.stat-card` / `.workflow-card` 等可点击卡片。

## [6.16.22] - 2026-12-09

### Changed / 变更

- Motion easing is consolidated into `--ease-out` / `--ease-spring` / `--ease-inout` tokens in `variables.css`; the checkbox, theme-toggle icon, toast, and skeleton shimmer curves now reference the tokens instead of inline `cubic-bezier` values.
- 动效缓动收敛为 `variables.css` 中的 `--ease-out` / `--ease-spring` / `--ease-inout` 令牌，复选框打勾、主题切换图标、toast 与骨架屏流光的内联 `cubic-bezier` 全部改引令牌。

## [6.16.21] - 2026-12-09

### Fixed / 修复

- The command palette, confirm and form modal overlays declare `role="dialog"` with `aria-modal`, and a shared focus controller in `stores.js` traps Tab inside the open dialog, focuses its primary control on open, and returns focus to the trigger on close; the confirm dialog lands on Cancel, so Enter no longer re-fires the destructive action behind it.
- 命令面板、确认框与表单弹窗遮罩补齐 `role="dialog"` 与 `aria-modal` 语义，`stores.js` 统一的模态焦点控制器把 Tab 锁在开着的对话框内、打开时聚焦主控件、关闭时归还触发元素；确认框默认聚焦取消按钮，Enter 不再直接触发背后的破坏性操作。

## [6.16.20] - 2026-12-09

### Changed / 变更

- Replaced fake `empty` loaders, `.loading-hint`, `.modal-loader`, and ad-hoc loading copy across all pages with a shared glass shimmer `skeleton` partial (`rows`, `cards`, `stage`) and inline stat placeholders, supporting light/dark themes, reduced motion, and reduced transparency.
- 新增玻璃流光骨架屏原语 `skeleton`（`rows` / `cards` / `stage` 三种形态及首页统计行内占位），统一替代全站以 `empty`、`.loading-hint`、`.modal-loader` 与零散文案充当的加载态，适配浅深色主题与减少动效/透明降级。

## [6.16.19] - 2026-12-09

### Fixed / 修复

- Segmented controls no longer paint hovered and active segments identically: `:hover:not(.active)` drops to a light accent tint while only `.active` keeps the solid accent fill.
- 分段控件的悬停态与选中态撞色修复：hover 降为主色浅底 `--accent-bg`，实心亮青只留给 `.active`，滑过未选中项不再出现两个「已选中」。

## [6.16.18] - 2026-12-09

### Changed / 变更

- Added `GET /api/files/thumb/:id` with `ETag`/`Cache-Control` caching and switched list previews (`fileThumbHtml`) and detail ambient backgrounds (`stage-ambient`) from raw originals to async-decoded thumbnails.
- 新增带 `ETag`/`Cache-Control` 缓存的 `GET /api/files/thumb/:id` 接口，将列表预览图（`fileThumbHtml`）与详情页环境光背景（`stage-ambient`）切换为异步解码缩略图。

## [6.16.17] - 2026-12-09

### Fixed / 修复

- The compact sort-field dropdown opt out of the shared `--ctrl-h` floor with `min-height: 0`, so it sits flush with the adjacent order button instead of a 34px box.
- 排序依据下拉的紧凑档显式退出 `--ctrl-h` 高度契约（`min-height: 0`），不再被 34px 下限撑高，与升/降按钮同高共线。

## [6.16.16] - 2026-12-09

### Changed / 变更

- The exposed-input base is now a zero-specificity `:where(...)` that excludes `.input-inline`, so classed inputs are no longer overridden by the 34px floor or the base focus ring. Every inline editor (table cells, group tabs, category sidebar) collapses onto one `.input-inline` primitive — invisible while readonly, accent-framed while editing — and the four hand-written row inputs move into a new `inlineRowInput` partial; the config filter and command-palette inputs stop re-declaring the base box.
- 直接暴露的输入框底座收进零特指度的 `:where(...)` 并排除 `.input-inline`，带类名的输入框不再被 34px 下限与底座焦点环反盖；所有行内编辑（表格单元格、标签组页签、分类侧栏）收敛到唯一原语 `.input-inline`（常态 readonly 隐形、编辑态主色描边），四处手写行内输入框收进新 partial `inlineRowInput`；配置页筛选框与命令面板输入框不再重复声明底座盒模型。

## [6.16.15] - 2026-12-09

### Changed / 变更

- A control-height contract (`--ctrl-h: 34px`, `--ctrl-h-sm: 28px`) now keeps text inputs, select triggers, `.btn` and `.decision-btn` collinear: buttons carry `min-height` so they can still grow with wrapped fields, while micro pieces (`.btn-xs`, `.sort-order-btn`) stay outside the contract.
- 建立控件高度令牌契约（`--ctrl-h: 34px`、`--ctrl-h-sm: 28px`）：文字输入框、下拉触发器与 `.btn` / `.decision-btn` 同行共线；按钮用 `min-height` 保留随字段长高的弹性，`.btn-xs`、`.sort-order-btn` 等微型件明确不参与。

## [6.16.14] - 2026-12-09

### Added / 新增

- `body` layers three low-saturation radial ambient light gradients (`--bg-ambient`) over `--bg` in both themes, automatically disabled under `prefers-reduced-transparency: reduce`.
- `body` 在浅色与深色主题下叠加三处低饱和度底景弥散光斑（`--bg-ambient`），并在 `prefers-reduced-transparency: reduce` 下自动关闭。

### Changed / 变更

- Category management lives in the tag page sidebar: inline rename (edit icon or double-click), inline add from the header icon button, and delete; a failed commit keeps the row open with its draft. `GET /api/categories` always returns the full list, both create endpoints return the new `id`, and adding switches to the new row in a single request. Category `description` has no WebUI edit entry (the endpoint stays).
- 分类管理并入标签页侧栏：内联改名（编辑图标或双击）、标题行图标按钮的行内新建、删除；提交失败保留编辑态与草稿。`GET /api/categories` 只回全量列表，两个新建接口回传 `id`，新建后一次请求即切到新行。分类 `description` 在 WebUI 不再有编辑入口（端点保留）。
- Tag-group tabs on the detail workbench edit in place (rename and create inline, both modals dropped); tabs gain `role=tablist`, focus rings, a per-tab tag count and a dedicated edit icon, and the default-group badge turns neutral.
- 详情页标签组页签改为原位内联编辑：重命名与新建都在页签行内完成，两处模态弹窗删除；页签补 `role=tablist`、焦点环、标签计数与编辑图标，默认组徽章改为中性色。
- Sidebar and tab inline editing share one `createInlineRowEditor` primitive, `.tab-action` / `.tab-inline-input` are defined exactly once, and the category sidebar keeps a stable count column (fixed action-area width, inset-shadow active marker, first-load-only loading hint).
- 侧栏与页签的行内编辑收敛为共享的 `createInlineRowEditor` 原语；`.tab-action` / `.tab-inline-input` 只定义一遍；分类侧栏计数列稳定（动作区常驻宽度、选中条用 inset 阴影、加载提示只在首次加载）。

### Fixed / 修复

- `inlineEdit` used the non-existent `this.effect` (crashing on every cell mount); it now runs a real `Alpine.effect` and releases it in `destroy()`, so re-rendered list rows no longer leak dead subscriptions.
- `inlineEdit` 此前调用不存在的 `this.effect`（每次挂载即崩）；改用真实的 `Alpine.effect` 并在 `destroy()` 中释放，行重绘不再累积失效订阅。

### Removed / 移除

- The standalone `/categories` and `/files/groups/*path` pages (templates, scripts, nav/page entries, the detail-page groups link) are deleted — the tag-page sidebar and the detail tabs fully cover them; the single-consumer `searchForm` partial is inlined back into the tag page.
- 删除独立的 `/categories` 与 `/files/groups/*path` 页（模板、脚本、注册项与详情页入口）：分类侧栏与标签组页签已完全覆盖；只剩一个调用方的 searchForm partial 内联回标签页。

## [6.16.13] - 2026-12-09

### Fixed / 修复

- `directoryTree` captures its host element at init so `afterRender` and sidebar navigation bindings work reliably when `x-html` evaluates on `.tree-root`, eliminating full-page reloads when switching files in the detail sidebar.
- `directoryTree` 在初始化时固定宿主元素，修复 `x-html` 在 `.tree-root` 上求值导致 `afterRender` 与页内点击拦截失效的问题，消除详情页侧栏切文件时的整页重载。

### Changed / 变更

- File detail switching now uses a `switching` transition without unmounting the workbench, highlights the sidebar target immediately, supports full-row clicks, updates sidebar indicators and ancestor counts in place, renames files without reloading, skips unindexed `/api/files/expand` probes in the detail sidebar, remembers tree scroll position, and adds `Cache-Control: private, max-age=60` to `/api/files/raw/:id`.
- 文件详情切换改为 `switching` 热过渡不再卸载工作台，点击侧栏整行可立即乐观高亮，行状态与祖先目录计数就地差量更新，重命名改为原地同步，详情侧栏跳过未索引目录探测并记忆滚动位置，`/api/files/raw/:id` 增加 `Cache-Control: private, max-age=60` 缓存头。

## [6.16.12] - 2026-12-08

### Fixed / 修复

- The in-page table of contents sends its first entry back to the top of the page, so the page header expands fully again instead of freezing slightly collapsed.
- 页内目录点击第一项时改为回到页首，标题栏不再停在微微收缩的状态，恢复完全展开。

## [6.16.11] - 2026-12-08

### Changed / 变更

- The flat-tag pagination HTTP test drops the page-head assertion that restates the repository's full ordering, keeping page size, the nested `path` composition and the cross-page boundary; the detail query test stops passing sort options the endpoint never reads.
- 标签平铺分页的 HTTP 用例删去复述仓储全序的页头断言，仅保留页长、嵌套 `path` 拼接与跨页边界；详情查询用例不再传接口根本不读的排序参数。

## [6.16.10] - 2026-12-08

### Changed / 变更

- Preset-value calls address tags by id: the tag page's add/remove-value actions and the detail page's value-choice fetch send `tag_id`, so nested same-name tags can no longer make a value land on the wrong tag.
- 预设值操作改按标签 ID 定位：标签页的加值/删值与详情页的候选值拉取都传 `tag_id`，嵌套同名标签不再可能把值落到错误的标签上。

## [6.16.9] - 2026-12-08

### Changed / 变更

- The paged concurrency guard moves from the caller's spec object into a `createListLoader(spec)` closure: sequence numbers can no longer be shared by accident between component instances, and search/category/tag/review all load through loaders.
- 分页并发序号从调用方的 spec 对象收进 `createListLoader(spec)` 闭包：两个组件实例再也不可能意外互吞响应，search/category/tag/review 四处全部改经 loader 加载。

## [6.16.8] - 2026-12-08

### Changed / 变更

- Detail/raw handlers drop their hand-built 404s: the missing-row status now comes from `serr.NotFoundf` through `respondServiceErr`, leaving no direct caller of `respondNotFound`/`respondInternalErr` outside the error exit.
- 详情与原文 handler 删除自构造 404：缺失行的状态码改由 `serr.NotFoundf` 经 `respondServiceErr` 给出，`respondNotFound`/`respondInternalErr` 不再有出口之外的直调。

## [6.16.7] - 2026-12-08

### Changed / 变更

- Internal error text no longer reaches clients: `respondServiceErr` logs untyped errors server-side and answers a generic 500 message, `HandleExport` routes through it instead of concatenating the raw error into the response, and the search 400 drops the JSON-parse detail.
- 内部错误原文不再外泄：`respondServiceErr` 对未分型错误改为服务端日志留原文、响应回通用 500 话术；`HandleExport` 改走该出口，搜索 400 去掉 JSON 解析细节。

## [6.16.6] - 2026-12-08

### Changed / 变更

- API verbs (`get/post/put/del/upload`) never reject: transport failures come back as an `{ok:false, net:true}` envelope, so the per-call `catch { API.onError(e) }` boilerplate is gone from all pages; each call site keeps its own failure voice (toast, inline error, or silent).
- API 动词（`get/post/put/del/upload`）不再 reject：传输层失败回 `{ok:false, net:true}` 信封，各页面约十八处 `catch { API.onError(e) }` 样板随之删除；失败播报方式（toast / 行内错误 / 静默）仍由各调用点自定。

## [6.16.5] - 2026-12-07

### Changed / 变更

- The single-consumer fake shared parts are inlined back into their pages: `pagedList` becomes categoryPage state, `delegate` becomes the tag page's click handler, and the misleading 单源 wording is dropped; `loadPaged` remains the one real shared list mechanism.
- 只有单一用户的伪共享件内联回页面：`pagedList` 回归 categoryPage 状态、`delegate` 回归标签页点击委托，删除「单源」误导措辞；列表机制的唯一共享层保留为 `loadPaged`。

## [6.16.4] - 2026-12-07

### Changed / 变更

- The three id parsers fold onto a single `parseIDs` core — a result shorter than the input means a malformed entry and the batch is refused; the batch-id 400 no longer echoes the offending value.
- 三个 ID 解析器收敛为单一 `parseIDs` 内核：解析结果短于输入即含坏值、整单拒绝；批量 ID 的 400 文案不再回显坏值。

## [6.16.3] - 2026-12-07

### Changed / 变更

- API layer comments drop the route section labels and the "is the JSON representation of" doc lines, keeping only the wire invariants.
- API 层删除路由段落标签与「is the JSON representation of」式 doc，仅保留线上契约不变量。

## [6.16.2] - 2026-12-07

### Fixed / 修复

- Home import now posts through the new `API.upload`, so a non-JSON gateway response degrades to the standard failure envelope instead of throwing.
- 首页导入改走新增的 `API.upload`，非 JSON 的网关响应降级为标准失败信封，不再抛异常。

## [6.16.1] - 2026-12-07

### Changed / 变更

- Frontend tests drop the assertions that mirror the label copy tables, keeping only the schema-driven behaviour.
- 前端测试移除复述文案对照表的断言，仅保留 schema 驱动的行为。

## [6.16.0] - 2026-12-07

### Changed / 变更

- New `/api/search/schema` and `/api/ai/schema` endpoints; the search builder and AI status badges now read the legal type/op and status sets from the server instead of mirroring them in JavaScript.
- 新增 `/api/search/schema` 与 `/api/ai/schema` 接口；搜索构建器与 AI 状态徽章改为从服务端读取合法的类型/操作符与状态集合，不再在 JS 里镜像。

## [6.15.2] - 2026-12-07

### Changed / 变更

- API tests drop the cases that restated the schema projection, the media extension list and a POST that never read the database; handler comments are trimmed to the invariants they state.
- 接口测试移除复述 schema 投影、媒体扩展名清单与未读库校验的 POST 用例；handler 注释精简为所陈述的不变量。

## [6.15.1] - 2026-12-07

### Changed / 变更

- `GET /api/ai/media/exts` now serves extensions from the shared `pkg/mediamime` table, so the media list gains `.ogv` alongside the unchanged image/video kinds.
- `GET /api/ai/media/exts` 改为由 `pkg/mediamime` 共享表供数，媒体清单在原有图片/视频大类下新增 `.ogv`。

## [6.15.0] - 2026-12-07

### Changed / 变更

- Go page templates now render with zero backend data: sidebar version metadata comes from `GET /api/meta`, navigation and the command palette render from `core/routes.js` (gated against `handlers.Pages` by `fe-check`), `handlers.Render` takes no data, and `fileDetailPage()` derives recommend mode from `location.pathname`.
- Go 页面模板改为零后端数据渲染：侧边栏版本由 `GET /api/meta` 获取，导航与命令面板由前端 `core/routes.js` 渲染（并由 `fe-check` 校验与 `handlers.Pages` 一致），`handlers.Render` 移除数据入参，`fileDetailPage()` 按 `location.pathname` 判定推荐模式。

- The config page replaces the dedicated `url` rule checker with a generic `pattern` regex checker and derives form widgets solely from `value_type`, `container`, and `rules`.
- 配置页移除专用的 `url` 校验器、改由通用 `pattern` 校验器按正则参数预检，并完全由前端按 `value_type`、`container` 与 `rules` 推导表单控件。

## [6.14.0] - 2026-12-07

### Changed / 变更

- core/utils.js splits into core/ai.js (badge/review shared pieces) and core/paged.js (pagination/selection), the AI recognition extension lists now come from GET /api/ai/media/exts fetched at boot with the tree awaiting it, and the config page drops the dead pattern checker, the multi-oneof fallback loop, and the impossible row-widget lookup.
- core/utils.js 拆出 core/ai.js（徽章/审核共享件）与 core/paged.js（分页/多选机制）；AI 可识别扩展名改由启动时 GET /api/ai/media/exts 供数、目录树等待落地；配置页删除死代码 pattern 校验器、多余的 oneof 回退与行控件的不可能分支。

## [6.13.0] - 2026-12-04

### Changed / 变更

- The config sidebar reuses the shared section-nav styling (one drift-free list), the tag page's flat rows use the same small buttons as the tree view, primary/danger colors are declared once for both button systems, and dead selectors (segmented anchors, textarea rules, modal checkbox carve-out, `.tag-list.scroll`, `.tree-dir-ring.is-done`) are deleted.
- 配置页目录并入通用 section-nav 样式，标签页平铺行按钮与树视图统一为同一套小按钮；主/危险配色在两套按钮间单源声明；死样式（`.segmented a`、textarea 规则、modal 复选排除、`.tag-list.scroll`、`.tree-dir-ring.is-done`）删除。

## [6.12.0] - 2026-12-04

### Changed / 变更

- Inline-edit cells take their value through a live getter and follow host changes via Alpine effect; the recommend page state now comes from a per-instance factory; tree tooltips carry structured JSON instead of a pipe/colon mini-format, so labels containing those characters can no longer break them.
- 行内编辑单元格改经活 getter 取值并用 Alpine effect 跟随宿主变化；推荐页状态改由每实例工厂构建；文件树悬停气泡改用 JSON 结构传递，文案含竖线或冒号不再破坏渲染。

## [6.11.0] - 2026-12-04

### Changed / 变更

- The file tree drops the dead 「未索引」 filter (the DB-built tree never yields unindexed leaves), out-of-range page responses are consumed directly without a second request, and the review list stops sending the ignored `group_by` parameter.
- 文件列表移除点了只会清空的「未索引」筛选（数据库建树里不存在未索引叶子）；翻页越界直接用后端已夹回的末页数据，不再二次请求；审核列表不再发送后端忽略的 `group_by` 参数。

## [6.10.0] - 2026-12-04

### Fixed / 修复

- The flat tag list and tag search now page over the recursive display path in SQL, so rows stay globally ordered across pages instead of being sorted within each tag_id page only.
- 标签平铺列表与标签搜索改为在 SQL 里按递归显示路径排序分页，跨页全局有序，不再出现按插入 id 分页后仅页内排序的错序。

## [6.9.0] - 2026-12-04

### Changed / 变更

- The search query builder renders its rows with Alpine `x-for` over the row objects instead of cloning `<template>` prototypes and replacing `__TOKEN__` placeholders, so condition values live on the rows, keystrokes no longer rebuild the whole tree, and the destroy/init plus path-delegation machinery is gone.
- 搜索条件构建器改为用 Alpine `x-for` 直接绑定行对象，不再克隆 `<template>` 原型并替换 `__TOKEN__` 占位符：取值存在行上，按键不重绘整棵树，配套的 destroy/init 与按路径事件委托一并删除。

## [6.8.1] - 2026-12-04

### Changed / 变更

- The tag page loads through the shared paged loader with a cached flat tag index, review thumbnails and diff cells come from shared helpers, the detail page's silent refresh reuses the single fetch path, tree dots and tooltips share one status color table, and CSS breakpoints collapse onto one documented scale.
- 标签页改走共享分页加载器并缓存扁平标签索引，审核页缩略图与差异单元格改由共享助手渲染，详情页静默刷新复用同一抓取路径，树的圆点与悬停气泡共用一张状态色表，CSS 断点合并为统一刻度。

## [6.8.0] - 2026-12-04

### Changed / 变更

- All paged endpoints share one clamp-and-reload helper and one page parser, the search payload carries tag paths only, the recommend page joins the page registry, and unused response payloads plus startup error-swallowing are gone.
- 分页接口统一走「越界钳制后重查」助手与统一页码解析（详情页非法页码回落到第 1 页而非报错），搜索结果的标签只回路径，推荐页并入页面注册表，分类/标签组写接口不再回传无人读取的负载，启动期模板与静态资源错误改为返回而非 panic 或丢弃。

## [6.7.15] - 2026-12-04

### Removed / 删除

- The suggestions endpoint always answers with file groups (the flat `items` branch had no caller), the expand API drops its unread `indexed` payload and `type` field, `Pagination` loses its unread `page_size`/`start`/`end`, and dead modal field branches, template id/class hooks and config CSS selectors are gone.
- 建议接口固定按文件分组返回（平铺 `items` 分支无调用方）；目录展开接口去掉无人读取的 `indexed` 与 `type`；`Pagination` 删除无人消费的 `page_size`/`start`/`end`；清理模态框死分支、模板死钩子与配置页死 CSS。

### Changed / 变更

- `RegisterBlock` is no longer part of the schema registry API, so WebUI tests inject fixture blocks via `app.WithSchemaBlocks`.
- 配置注册表不再导出 `RegisterBlock`，WebUI 测试改经 `app.WithSchemaBlocks` 注入夹具配置块。

## [6.7.14] - 2026-12-04

### Fixed / 修复

- Stale detail responses are dropped after switching files, Enter no longer saves a modal from its buttons or dropdown trigger, and the tag-values batch endpoint is keyed by tag id.
- 切换文件后迟到的旧详情响应会被丢弃；模态框里在按钮或下拉触发器上按 Enter 不再误触发保存；标签预设值批量接口改为按标签 ID 归组。

## [6.7.13] - 2026-12-04

### Fixed / 修复

- Video previews attach their element through PhotoSwipe 5's content API, search history survives Alpine proxies, tag-page searches switch to the flat view, tag edits send the parent name, zero-size conditions stay, group writes omit `group_id=0`, Shift+click selects ranges, modified tree clicks open a new tab, and invalid integers reach the config save.
- 视频预览按 PhotoSwipe 5 的内容 API 挂载元素，搜索历史在 Alpine Proxy 下保留条件，标签页搜索切到平铺视图，标签编辑提交父标签名，0 大小条件保留，分组写省略 `group_id=0`，Shift+点击连选，修饰键点击文件树新开标签页，非法整数进入保存校验。

## [6.7.12] - 2026-12-04

### Changed / 变更

- Paginated endpoints answer an out-of-range page with the last page's rows in the same response, and the SQL-shape tests, unused helpers and stale comments are gone.
- 分页接口在页码越界时直接返回末页数据，删除 SQL 形态测试、无调用辅助函数与失实注释。

## [6.7.11] - 2026-12-04

### Changed / 变更

- Template tests that scanned internal Alpine bindings are gone, the query-builder prototype test and the backup card class assertion are gone, and the step-file test asserts navigation instead of restating its own selector.
- 删除扫描 Alpine 内部绑定的模板测试，删除查询构建器原型测试与备份卡片类名断言，文件步进测试改为断言实际跳转而非复述选择器。

## [6.7.10] - 2026-12-04

### Changed / 变更

- The orphan tag-group JSON route and its tests are gone, and comments about command items, store load order and the search completion flag now match the code.
- 删除无调用的标签组 JSON 路由及其测试，命令面板、store 加载顺序与搜索完成标记的注释改为与代码一致。

## [6.7.9] - 2026-12-04

### Fixed / 修复

- File detail and recommend pages load their first group without sending `group_id=0`, the flat tag view reloads its index from the flat endpoint, tag-value rows fill the tag field, size conditions honour the 1 MB default, and narrow stat cards override the desktop padding.
- 文件详情与推荐页首次加载不再发送 `group_id=0`，平铺标签视图从扁平接口重拉索引，标签值条件写回标签字段，大小条件遵循 1 MB 默认值，窄屏统计卡片覆盖桌面内边距。

## [6.7.8] - 2026-12-04

### Changed / 变更

- The command palette reads the nav list injected from `handlers.Pages`, file DTO mapping is shared, partial templates load from a glob, and the groups page no longer issues a second request.
- 命令面板改读从 `handlers.Pages` 注入的导航清单，文件 DTO 映射单点化，partial 模板按 glob 加载，标签组页面不再发第二次请求。

## [6.7.7] - 2026-12-03

### Fixed / 修复

- The flat tag view's parent autocomplete uses a freshly loaded full index, expanding a collapsed node re-attaches drag handles, search rows carry `tag_done`, an unparseable `group_id` is a client error, and all six stat cards stagger their entrance.
- 平铺标签视图的父标签联想改用重新拉取的完整索引，展开折叠节点后重新挂载拖拽句柄，搜索结果行带上 `tag_done`，非法 `group_id` 返回客户端错误，六张统计卡片全部参与入场错峰。

## [6.7.6] - 2026-12-03

### Fixed / 修复

- Explicit empty `parent_tag_name` promotes a child tag to root, active SSE streams cancel immediately on shutdown and emit `: keepalive` comments while idle, failed uploads close handles and remove orphan files, and empty lists return `0/0` pagination bounds.
- 显式空 `parent_tag_name` 会把子标签提升为根标签，活跃 SSE 连接在停机时立即取消且空闲心跳改发 `: keepalive` 注释，上传失败时及时关闭句柄并清理孤儿文件，空列表分页起止归零。

- Modal autocomplete renders a single input with tag categories, search restores from the URL in one request and renders OR/`tag_value` summaries accurately, nav badges poll `/api/stats` once, fallback polling uses the shortest active interval, the file tree aggregates AI status bottom-up and clears its settle timer, and detail shortcuts skip unindexed rows.
- 弹窗自动补全只渲染单个输入框并显示标签分类，搜索从 URL 还原仅发一次请求并正确渲染 OR 与 `tag_value` 摘要，导航角标改为单次 `/api/stats` 请求，降级轮询取最短活跃间隔，文件树自底向上汇总 AI 状态并在销毁时清理落位定时器，详情页快捷键跳过未索引行。

- Search rows tear down replaced Alpine subtrees before re-rendering, so dropdown escape listeners no longer accumulate.
- 搜索条件行重绘前先销毁被替换的 Alpine 子树，下拉框的 Esc 监听器不再累积。

- Escape closes an open dropdown before the modal/palette/confirm behind it, multipart config saves keep their fields, and the settings page drops its retired Bool/Array branches and always-empty positional/container rule fields.
- Escape 先只关下拉、再管弹窗/命令面板/确认框，multipart 配置保存不再丢字段，设置页移除已下线的 Bool/Array 分支与恒空的 positional/container 规则字段。

### Changed / 变更

- Stats and file detail handlers use count-only and direct path queries, utility classes live in `@layer utilities`, `--tree-row-h` is explicit for the tree and compact sidebar, dead CSS/animations are removed, and unused config CRUD routes are dropped.
- 统计与文件详情接口改用纯计数与直查路径，工具类迁入 `@layer utilities`，文件树与紧凑侧栏显式定义 `--tree-row-h`，清理死 CSS/动画，并下线未使用的配置 CRUD 路由。

- Uploads, playable-video classification, suggestion packing and config schema projection move from HTTP handlers into the file/AI/config services and `pkg/mediamime`.
- 上传落盘、可播视频判定、建议装箱与配置 Schema 投影从 HTTP Handler 下沉到 file/AI/config 服务与 `pkg/mediamime`。

## [6.7.5] - 2026-12-03

### Changed / 变更

- The file detail header no longer shows the raw database ID, leaving only the path.
- 文件详情页头不再显示数据库内部 ID，只保留文件路径。

## [6.7.4] - 2026-12-03

### Changed / 变更

- The AI tagging nav icon now uses larger, heavier sparkles that match the optical weight of the outline icon set.
- AI打标的导航图标改用更大更重的 sparkles，与描边图标的视觉重量保持一致。

## [6.7.3] - 2026-12-03

### Changed / 变更

- The review queue is renamed to AI tagging across the sidebar, page header, command palette and home workflow, with a new sparkles icon.
- 待审队列在侧栏、页头、命令面板与首页工作流统一更名为「AI打标」，并改用新的 sparkles 图标。

## [6.7.2] - 2026-12-03

### Changed / 变更

- File and directory rows now place the size or completion ratio before the status dot/ring, keeping the indicator in one aligned column.
- 文件与目录行把文件大小/完成比例放到状态圆点、进度环前面，状态指示列保持垂直对齐。

## [6.7.1] - 2026-12-03

### Changed / 变更

- The review queue task table and grouped suggestions now render declaratively with keyed Alpine `x-for`, preserving checkbox transitions and thumbnail nodes without manual DOM patching; `GET /api/categories` supports `all=1`, `API` mutations fall back cleanly on non-JSON responses, and unused legacy CSS tokens and overfitted test helpers are removed.
- 待审队列任务表与按文件分组建议改用 Alpine keyed `x-for` 声明式渲染，保留复选框过渡动画与缩略图复用并移除手工 DOM 补丁；`GET /api/categories` 新增 `all=1` 支持，写操作遇到非 JSON 响应时优雅降级，并清理零引用 CSS 变量与过拟合测试样板。

### Fixed / 修复

- `GET /api/files/expand` always returns empty arrays instead of `null`, `GET /api/files` maps tree errors through `respondServiceErr`, file uploads refuse overwriting existing workspace files with HTTP 409, and global keyboard shortcuts guard missing Alpine stores.
- `GET /api/files/expand` 空列表固定返回 `[]` 而非 `null`，`GET /api/files` 建树失败统一走 `respondServiceErr`，文件上传拒绝静默覆盖工作区同名文件（返回 409），全局快捷键补齐 Alpine store 空判。

## [6.7.0] - 2026-12-03

### Changed / 变更

- The file detail workbench (including random-tagging mode) now shows and reviews the file's pending AI suggestions inline above its existing tags, with per-row edit plus approve/reject-all actions.
- 文件详情工作台（含随机打标模式）在已有标签上方就地展示并审核该文件的 AI 待审建议，支持单条编辑与全部通过/拒绝。

- AI review rows, page toolbars, stacked table action columns, tag-tree rows and dialog button bars now wrap instead of clipping on narrow or medium screens, and concurrent AI review triggers are ignored while a request is in flight.
- 详情页 AI 待审行、页面工具栏、窄屏堆叠表格操作列、标签树行与弹窗按钮栏在窄屏/中等宽度下自动换行不再被裁切，并发触发的 AI 审核请求在提交期间被忽略。

### Fixed / 修复

- Narrow review task rows keep each file thumbnail grouped with its filename instead of spreading it into the middle of the cell.
- 窄屏待审任务行把文件缩略图与文件名保持成组，不再被拆到单元格中间。

- Review suggestion checkboxes keep their DOM nodes when the selection changes, so the check animates like the file tree instead of snapping on a re-render.
- 待审建议的复选框在选中状态变化时不再重建节点，勾选动效与文件树一致。

## [6.6.2] - 2026-12-03

### Changed / 变更

- Enlarged directory progress rings to 20px with a 10px core dot that supports two- and three-way color splits when multiple AI states coexist in a subtree.
- 目录完成度进度环放大至 20px、环心放大至 10px，并在子树同时存在多种 AI 状态时支持双色/三色拼色。

## [6.6.1] - 2026-12-03

### Changed / 变更

- Directory rows in the file tree now show a 15px completion ring with an inner AI-status dot and a compact ratio, reusing the hover glass tooltip; file status dots are unified at 15px with dark embedded counts.
- 文件树目录行改为 15px 完成度进度环（环心聚合子树 AI 状态点）与紧凑完成比例，并复用悬停玻璃气泡；文件状态圆点统一为 15px 并采用黑色内嵌数字。

## [6.6.0] - 2026-12-03

### Changed / 变更

- The file tree replaces its text status pills with compact color-split status dots that embed the tag count and show a detail tooltip.
- 文件树用紧凑的拼色状态圆点替代文字状态胶囊，圆点内嵌标签数并带详情气泡。

### Fixed / 修复

- The file groups page back link resolves to the file detail URL again.
- 文件标签组页的「返回文件详情」链接恢复跳转。

## [6.5.5] - 2026-12-02

### Fixed / 修复

- The collapsed sidebar centers the pending-review badge text and the theme toggle icon.
- 折叠侧边栏中，待审角标数字与明暗切换图标恢复居中。

## [6.5.4] - 2026-12-02

### Changed / 变更

- Clicking the current page number no longer refetches the list, and task-table actions use the shared decision button styling.
- 点击当前页码不再重复请求列表，任务表操作按钮统一为共享决策按钮样式。

## [6.5.3] - 2026-12-02

### Changed / 变更

- The shared pager now exposes clickable page numbers with first/previous/next/last icon controls, and confirmation actions share a text-first decision button component.
- 全站分页改为可点击页码，并带首页/上一页/下一页/末页图标按钮；确认、取消、拒绝、删除统一为文字优先的决策按钮组件。

## [6.5.2] - 2026-12-02

### Changed / 变更

- The review queue caps each page at ten suggestions while keeping every file whole; a file that does not fit moves to the next page, and a file over the budget gets its own page.
- 待审队列每页最多 10 条建议，文件不跨页；放不下的文件整组移到下一页，超过 10 条的单文件独占一页。

## [6.5.1] - 2026-12-02

### Changed / 变更

- The review page's "发起识别" group keys its stored collapsed state by the element id, so the anchor and the saved toggle name the same group.
- 待审页「发起识别」折叠组用元素 id 作为存储键，锚点与已存的开关状态指向同一个组。

## [6.5.0] - 2026-12-02

### Changed / 变更

- The review queue groups pending suggestions by file, one page of ten files, with a per-file header and a select-all for each file; the match filter runs on the server and the pager counts files. Switching filters clears the previous page while the new one loads, and each file's select-all has an accessible name and a mixed state for partial selections.
- 待审队列按文件分组展示待审建议，每页 10 个文件，文件头带全选；匹配过滤由服务端执行，分页按文件计数。切换过滤时先清空旧页再加载，文件全选带无障碍名称并在部分选中时显示半选态。

- SSE refreshes that overlap an initial or paging load no longer leave the task and suggestion lists stuck on 加载中.
- SSE 刷新与初始加载或翻页加载重叠时，任务列表和待审列表不再一直停在「加载中」。

## [6.4.13] - 2026-12-02

### Fixed / 修复

- Tag suggestion dropdowns close when their input loses focus instead of staying open until a selection or Escape.
- 标签联想下拉在输入框失焦时收起，不再等到选中或按 Esc 才关闭。

- An open tag suggestion list consumes Escape, so the first press only closes the list and the surrounding modal closes on the next press.
- 标签联想列表打开时消费 Esc，第一次只收起列表，弹窗留到下一次按键再关闭。

## [6.4.12] - 2026-12-02

### Fixed / 修复

- Collapsed cards expand when the URL points at their element id, so `/review#ai-enqueue-card` no longer lands on a collapsed bar.
- 折叠卡片在 URL 命中元素 id 时自动展开，`/review#ai-enqueue-card` 不再停在折叠条上。

## [6.4.11] - 2026-12-01

### Changed / 变更

- The home console orders overview, workflows, scan/import and backup, and the scan shortcut expands the scan card before scrolling to it.
- 首页改为概览、常用工作流、扫描与导入、数据备份的顺序，「扫描目录」入口先展开扫描卡片再滚动过去。

- Stat cards link to their pages, use a fixed 3×2 grid, and the completion bar carries a percentage readout.
- 统计卡改为可点击链接并使用固定 3×2 栅格，完成度进度条补上百分比读数。

## [6.4.10] - 2026-12-01

### Changed / 变更

- The database export card moves from the system config page to the home console, next to the workflow shortcuts.
- 数据导出卡片从系统配置页移到首页，和常用工作流放在一起。

## [6.4.9] - 2026-12-01

### Fixed / 修复

- The file page locks outer scrolling so the tree scrolls independently without the page header overlapping sticky directory rows; sticky directory rows stay near-opaque on hover instead of revealing rows underneath; hiding the current-file band inside a collapsed folder resets its offset so the sidebar scrollbar no longer overscrolls.
- 文件管理页锁定外层滚动并让目录树独立滚动，标题栏不再遮挡吸顶目录行；吸顶目录行悬停时保持近不透明底色，不再透出下方文件行；折叠目录隐藏当前行色带时归零偏移，侧栏滚动条不再多出空白行程。

## [6.4.8] - 2026-12-01

### Changed / 变更

- Select carets rotate and tint while their menu is open, and checkbox checks pop in with a transition.
- 下拉箭头在菜单展开时翻转变色，复选框勾选增加弹入过渡。

## [6.4.7] - 2026-12-01

### Fixed / 修复

- Open dropdowns inside a card stay above the following cards instead of being clipped by them.
- 卡片内打开的下拉列表不再被后面的卡片遮挡。

## [6.4.6] - 2026-12-01

### Changed / 变更

- The review queue's enqueue card uses the shared collapsible frame, so every collapsible card has the same header and keyboard behavior.
- 待审队列的发起识别改用公共折叠卡片，所有折叠块的标题行与键盘操作保持一致。

### Fixed / 修复

- The file page shows its empty state instead of the success message "ok" when the workspace holds no files.
- 空工作区下文件页显示空态，不再把成功提示「ok」当成错误文案。

## [6.4.5] - 2026-12-01

### Changed / 变更

- The config page's item filter now sits above the directory rail.
- 配置页的配置项筛选框移到目录栏上方。

### Fixed / 修复

- Jumping to the first directory entry returns the config page to the top, leaving the header fully expanded.
- 点击配置目录首项回到页面顶部，标题栏保持完全展开。

## [6.4.4] - 2026-12-01

### Changed / 变更

- The scan and import section moves to the home console, collapsing like a config group; the file page becomes a full-width file list.
- 扫描与导入移到首页控制台，按配置分组的方式折叠；文件页变为整宽文件列表。

## [6.4.3] - 2026-12-01

### Changed / 变更

- Section rails and the config directory share one scrollspy implementation; the config directory re-attaches after async cards render.
- 页内目录与配置目录共用同一套 scrollspy 实现，配置目录在异步卡片渲染后重新挂载。

## [6.4.2] - 2026-12-01

### Fixed / 修复

- The header progress recomputes when the viewport or page content resizes, so the collapsed width stays correct after async data loads.
- 视口或页面内容尺寸变化时重算标题进度，异步数据加载后收缩宽度仍正确。

## [6.4.1] - 2026-11-30

### Fixed / 修复

- The config page's collapsed header now matches its directory rail width; every rail and the collapsed header share one default width variable.
- 配置页收缩后的标题与目录栏同宽；所有目录栏与收缩标题共用同一个默认宽度变量。

## [6.4.0] - 2026-11-30

### Changed / 变更

- Every page now has a section-directory rail; the page header stays visible and shrinks continuously with scroll from the content width to the rail width, completing exactly when the content top reaches the header's original top, and the tag and file-detail workbenches seat the title in the rail column.
- 每个页面新增页内目录栏；吸顶页头始终可见，随滚动从内容宽度连续收窄到目录栏宽度，并在内容顶部到达原标题栏顶部时恰好收满；标签页与文件详情工作台把标题放进目录栏顶部。

## [6.3.1] - 2026-11-30

### Fixed / 修复

- The page header stays visible and interpolates its padding and title size continuously with scroll progress, replacing the retract/compact behavior.
- 页头保持可见，内边距与标题字号随滚动进度连续插值，取代向下收起/紧凑态的行为。

## [6.2.0] - 2026-11-30

### Changed / 变更

- Adds a page header bar with an action slot, a Ctrl/Cmd+K command palette, a live review badge, a stats-backed home console, detail-page keyboard flow with recent tag chips, and review one-click/range/filter actions; unifies split layouts, status metadata, confirm variants and file thumbnails, and polishes the tag/file/search/config workflows.
- 新增带操作插槽的页头栏、Ctrl/Cmd+K 命令面板、待审实时角标、由统计接口驱动的首页控制台、详情页键盘流与最近标签芯片、待审单行/连选/过滤操作；统一分栏布局、状态元数据、确认弹窗分级与文件缩略图，并打磨标签/文件/搜索/配置页工作流。

### Fixed / 修复

- Pages share one SSE connection per stream, the flat tag editor prefills the saved description, the command palette supports arrow-key navigation, and thumbnail hover zoom no longer clips as aggressively in tables.
- 同页面按流复用一条 SSE 连接，标签平铺编辑弹窗回填已保存描述，命令面板支持方向键选择，表格内缩略图悬停放大的裁切明显收敛。

## [6.1.4] - 2026-11-29

### Fixed / 修复

- With `--source` pointing elsewhere, previews and uploads use that workspace, and service refusals return their own 400/404/409 instead of 500.
- `--source` 指向其他目录时，预览与上传改用该工作区；服务拒绝返回 400/404/409 而不是 500。

## [6.1.3] - 2026-11-29

### Changed / 变更

- Missing resources answer 404, duplicates and state conflicts answer 409, and unexpected failures answer 500; page templates, routes and the sidebar now come from one `handlers.Pages` registry.
- 资源不存在返回 404，重名与状态冲突返回 409，未预期失败返回 500；页面模板、路由与侧边栏统一由 `handlers.Pages` 清单驱动。

## [6.1.2] - 2026-11-29

### Changed / 变更

- `--source` is resolved to an absolute workspace instead of changing the process directory, and SIGINT/SIGTERM now close the listener before stopping the AI worker.
- `--source` 解析为绝对工作目录而不再切换进程目录，SIGINT/SIGTERM 先关闭监听再停止 AI worker。

## [6.1.1] - 2026-11-29

### Changed / 变更

- Tag listing and creation read the category once by id, and the autocomplete loads every tag with one `all=1` request instead of paging.
- 标签列表与新建按 id 只查一次分类，自动补全用一次 `all=1` 请求取回全部标签，不再分页循环。

## [6.1.0] - 2026-11-29

### Changed / 变更

- `api/file.go` splits into tree/detail/tag/group files, handlers answer through `respondOK`/`respondErr` and shared uint parsers, `DELETE /api/tags/values` drops the unused `:id`, and the search builder renders rows from JS factories instead of `__QB*__` prototypes.
- `api/file.go` 拆为 tree/detail/tag/group 四个文件，处理器改用 `respondOK`/`respondErr` 与共享整数解析 helper，`DELETE /api/tags/values` 去掉无用的 `:id`，搜索构建器改由 JS 工厂直接渲染行骨架而非 `__QB*__` 原型。

## [6.0.2] - 2026-11-29

### Changed / 变更

- Review-dialog help text and badge tooltips are shortened and freed of layout-direction wording; the category-bar drag tooltip and the file-detail error hint are corrected; over-fitted frontend source-snapshot tests are removed — the JS↔template load contract and load-bearing template invariants sit behind check_frontend.sh sentinels while module behavior stays covered by node tests; page and API comments are trimmed to concise invariant notes.
- 审核弹窗 help 与徽章 tooltip 精简并去掉排版方位措辞；分类栏拖拽提示与文件详情错误空态文案修正；删除过拟合的前端源码快照测试——JS↔模板加载契约与承重模板不变量改由 check_frontend.sh 哨兵看守，模块行为仍由 node 测试覆盖；页面与 API 注释压缩为简明的不变量说明。

## [6.0.1] - 2026-11-29

### Changed / 变更

- API handlers now resolve tag paths and tag name/ID lookups through `tag.Service` (backend decoupling); routes, JSON shapes, and page behavior are unchanged.
- API 处理器的标签路径与标签名/ID 解析改经 `tag.Service`（后端解耦）；路由、JSON 结构与页面行为不变。

## [6.0.0] - 2026-11-22

### Added / 新增

- The home page gained a feature-entry card carrying the 随机打标 button.
- 首页新增功能入口卡，内含「随机打标」按钮。
- The desktop sidebar collapses to an icon rail via the brand-row button; the state persists in localStorage (`tagfile_sidebar_collapsed`) and restores on first paint. Labels return as link `title` tooltips.
- 桌面端侧栏可由品牌行按钮折叠为图标栏；折叠态存 localStorage（`tagfile_sidebar_collapsed`）且首帧即恢复，折叠后导航名以链接 title 提示保留。
- Directory rows in the tree stick while scrolling and stack one per depth (`--td`), so the ancestor chain stays visible; a row releases at its subtree's end.
- 目录树支持黏性层级：滚动时目录行吸顶、按深度逐层叠放，祖先链常驻可见，滚过本目录子树末各自离场。
- The media stage lays each image/video's own blurred, enlarged copy under the content as ambient backdrop, so any aspect ratio sits on content-derived color instead of the flat dark field; stage media keeps square corners.
- 媒体舞台以内容自身的模糊放大拷贝作氛围底：任何比例的图片/视频都垫在取自画面本身的底色上，不再摊在纯色暗板上；主体画面保持方角。
- Clicking stage media opens a full-screen viewer (vendored PhotoSwipe 5): wheel and trackpad pinch zoom the image itself — never the page — with pan and drag; videos play with controls via a dedicated expand button; no cross-file paging by design.
- 点击舞台媒体打开全屏查看器（vendor PhotoSwipe 5）：滚轮与触控板捏合缩放的是图片本身而非整页，支持拖拽平移；视频经独立展开按钮在查看器内播控；按设计不做跨文件翻页。
- The settings page gained a sticky left directory sidebar: one entry per config group (with invalid counts) plus 数据导出, click-to-scroll and scroll-synced highlight; hidden in the stacked narrow-screen layout.
- 配置页新增左侧黏性目录栏：每个配置分组一条目（含非法计数）加「数据导出」，点击滚到卡片、滚动反向高亮当前项；窄屏堆叠布局下隐去。

### Changed / 变更

- Search builder row skeletons now clone the Go partial prototypes rendered in `search.html` (token substitution), ending the hand-written DOM duplicate in `main.js`.
- 搜索构建器行骨架改为克隆 search.html 里的 Go partial 原型（标记替换注入行参数），行内手拼 DOM 双源归一。
- The recommend pipeline state and draw logic moved out of `fileDetailPage` into `pages/file/recommend.js` (`recommendMixin`); the workbench only mounts it.
- 随机推荐的状态与抽题逻辑从 `fileDetailPage` 拆至 `pages/file/recommend.js`（`recommendMixin`），详情工作台仅保留宿主挂载。
- SSE subscription with polling fallback moved to `core/events.js` (`subscribeEvents`), shared by the workbench and review pages.
- AI 推送订阅与轮询兜底抽为 `core/events.js` 的 `subscribeEvents`，详情工作台与审核页共用。
- The full-screen viewer and media pre-measure moved to `core/lightbox.js` (`MediaViewer.open`); the workbench keeps only the clickable entry.
- 全屏查看器与媒体预量抽为 `core/lightbox.js` 的 `MediaViewer.open`，工作台仅保留点击入口。
- Tag and directory suggestion dropdowns share one keyboard-nav primitive (`suggestKeydown`); the Enter semantics differ by flag, as before.
- 标签联想与目录联想的键盘导航归一为 `suggestKeydown` 原语，Enter 吃键语义按宿主配置各保留。

### Fixed / 修复

- Clicking a search history entry refills the query builder and runs the search; the handler referenced an undefined variable so history clicks never restored a query.
- 点击搜索历史条目会回填查询构建器并执行搜索；此前处理函数引用未定义变量，历史回填从不生效。

### Removed / 移除

- The no-op `POST /api/files/refresh` and the detail response's same-directory listings are dropped; the tree button now reads 刷新 and reloads the tree directly, the file tree ships AI status keyed by file id, and page handlers reuse one template renderer with a trimmed template FuncMap.
- 下线空操作 `POST /api/files/refresh` 与详情响应中的同目录清单；按钮改为「刷新」并直接重载目录树，文件树按文件 ID 附带 AI 状态，页面 handler 复用常驻模板渲染器并精简模板函数表。

## [5.25.0] - 2026-11-22

### Changed / 变更

- Random tagging is entered from the file-list toolbar (dice button) as a feature entry; the sidebar nav no longer carries it.
- 随机打标改为文件列表工具栏里的功能入口（骰子按钮），侧栏导航不再单列此项。

## [5.24.0] - 2026-11-22

### Changed / 变更

- Expanding or folding a directory in the tree animates its content height (0.3 s); the caret rotation and the height unfold share the same beat.
- 目录树展开/折叠带 0.3s 内容高度动画，箭头旋转与高度开合同一拍。

## [5.23.0] - 2026-11-22

### Changed / 变更

- The workbench sidebar header carries only the sort control; every detail landing expands the ancestors and scrolls the current row into view. The SSE detail fingerprint tracks rendered fields only.
- 工作台侧栏头部只留排序控件；每次详情落位自动展开祖先目录并把当前行滚进视口。SSE 详情指纹只盯渲染中的字段。
- The current-file marker is a full-bleed band that glides between rows (0.25 s) and re-seats after folds, lazy appends, refreshes, and re-renders; in-place row repaints keep content without replaying the row fade-in.
- 当前文件标记是一条通栏色带，行间平移落位（0.25s），折叠、懒追加、刷新、重渲染后重新贴合所在行；打标/完成/AI 的就地重画只换内容，不重放行级淡入。

### Fixed / 修复

- `decodePath` uses `decodeURIComponent` — the exact inverse of `encodePath` — so URLs containing reserved characters (`#`, `,`, `?`) resolve to the tree row and highlight correctly.
- `decodePath` 改用 `decodeURIComponent`（`encodePath` 的严格逆运算），带保留字符（`#`、`,`、`?`）的 URL 直开能落回与树行一致的路径并正确高亮。

## [5.22.0] - 2026-11-22

### Added / 新增

- The directory sidebar is resizable by a col-resize handle (180–480 px) on the workbench and tag pages; the width persists in localStorage (`tagfile_dir_width`) as a root CSS variable shared by both pages. Double-click/Enter restores the default, arrow keys step 16 px.
- 目录侧栏可在缝隙把手上拖宽（180–480px，工作台与标签页），宽度存 localStorage（`tagfile_dir_width`）并写进根 CSS 变量、两页共用。双击/Enter 恢复默认，方向键步进 16px。

## [5.21.0] - 2026-11-21

### Changed / 变更

- The directory tree is one shared Alpine component (`core/tree.js`, `directoryTree`): full-tree loading, per-level sorting, `<details>` rendering, `tagfile_tree_open:*` fold memory, and lazy loading of unindexed children have a single source; the list page runs on it unchanged.
- 目录树机制单源进共享 Alpine 组件 `core/tree.js`（`directoryTree`）：全树加载、逐级排序、`<details>` 渲染、`tagfile_tree_open:*` 折叠记忆、未索引子项懒加载；列表页换挂后行为不变。
- The workbench sidebar uses that full collapsible tree instead of flat directory lists: clicking a file switches it in place, each detail landing reveals the current row, and tag/done/AI updates repaint just that row.
- 工作台侧栏用完整折叠树替换平面目录列表：点文件就地切换，每次详情落位定位当前行，打标/完成/AI 更新只重绘该行。
- Directory and file names ellipsize and the sidebar reserves its scrollbar gutter; the dir-header breadcrumb shows only the leaf directory name (full path on hover); the sidebar sort control orders tree levels client-side.
- 目录名/文件名省略号截断、侧栏预留滚动条 gutter；头部面包屑只显示末级目录名（悬停看全路径）；侧栏排序控件改为客户端排树层级。

## [5.20.0] - 2026-11-21

### Changed / 变更

- The file detail page is rebuilt as a tagging workbench: a command header (file identity + pipeline step), a dark media stage, and a dedicated tagging panel; recommend mode drives 「完成并下一个 / 下一个 / 跳过」, direct-open keeps the 「标记完成」 toggle.
- 文件详情页重排为打标工作台：命令头（文件身份 + 流水线动作）、深色媒体舞台、独立打标面板；推荐模式走「完成并下一个 / 下一个 / 跳过」，直开模式保留「标记完成」开关。
- Renaming moved into the filename itself (inline edit), the metadata table collapsed to a meta line plus stage footer, and the tag table became compact rows that fit the narrow panel.
- 重命名收进文件名行内编辑；元数据表收成一行信息加舞台脚注；标签表改为适配窄面板的紧凑行。
- The workbench live-updates over the AI SSE stream: a `change` event silently re-reads the detail and a fingerprint over the rendered fields gates the apply; environments without EventSource fall back to a low-frequency silent poll; the 「刷新」 button is removed.
- 工作台经既有 AI SSE 流推送刷新：`change` 事件静默重读详情，渲染字段指纹闸住落位；无 EventSource 的环境退回低频静默轮询；「刷新」按钮删除。

## [5.19.1] - 2026-11-21

### Fixed / 修复

- The directory sidebar uses the shared `revealUp 0.45s forwards` entrance like the other panels, with both reduced-motion guards listing it.
- 目录侧栏改用与其他面板相同的 `revealUp 0.45s forwards` 入场配方，并纳入两处 reduced-motion 兜底。

## [5.19.0] - 2026-11-21

### Changed / 变更

- One content region = one raised panel; panels never nest. The search page states, the detail/recommend placeholders, the unsupported-video notice, and the tag add-form now sit as sections inside their panels; nested query-builder groups keep the dashed marker without the glass recipe.
- 容器语言一条规则：一块内容区 = 一块面板，面板不套面板。搜索页空态、详情/随机打标占位、不支持视频提示、标签页加标签表单四处归位到面板内分区；查询构建器嵌套分组保留虚线标记、去掉玻璃配方。

## [5.18.0] - 2026-11-21

### Added / 新增

- An icon system: a 30-symbol stroke sprite (`partials/icons.html`) reached via `{{template "icon"}}` in templates and `iconHtml()` in JS, styled once as `.icon`; a test pins sprite↔call-site parity and the `empty` partial takes icon names.
- 新增图标系统：30 枚描边图标集中为 sprite（`partials/icons.html`），模板侧 `{{template "icon"}}`、JS 侧 `iconHtml()` 调用，外观单源于 `.icon`；测试钉住 sprite 与调用点一一对应，`empty` partial 改收图标名。

### Changed / 变更

- Every emoji/unicode glyph that stood in for an icon now uses a sprite icon (nav, stat labels, empty states, file types, drag handles, disclosure carets, toasts, sort/back arrows, theme toggle).
- 所有以 emoji/unicode 字符充当图标之处（导航、统计标签、空态、文件类型、抓手、展开箭头、toast、排序/返回箭头、主题开关）换为 sprite 图标。

### Fixed / 修复

- The tag-tree drag handle has its base opacity in `tree.css`, so the hover reveal rule takes effect.
- 标签树拖拽抓手的基线透明度落进 `tree.css`，悬停显形规则真正生效。

## [5.17.1] - 2026-11-21

### Changed / 变更

- Two redundant empty-state sub-hints (recommend scope, search initial) are removed.
- 删除两处冗余空态副文案（随机打标范围提示、搜索初始提示）。

## [5.17.0] - 2026-11-20

### Added / 新增

- The review page's directory field is a combobox with keyboard-navigable candidates from a new `GET /api/files/dirs`, pruned by `scan_exclude`; a failed fetch only drops the suggestions, manual input still works.
- 审核页目录输入框改为组合框，候选来自新增的 `GET /api/files/dirs`（已按 `scan_exclude` 剪枝），支持键盘导航；拉取失败只失去联想，不挡手工输入。

### Changed / 变更

- The 发起识别 form is a two-row grid with input, checkboxes, and button aligned on control centres; single column on narrow screens.
- 「发起识别」表单改为两行网格，输入框、复选框与按钮按控件中心对齐；窄屏回退单列。
- The enqueue card raises its z-index only while its dropdown is open, and `--menu-bg` moved to 0.98 alpha, fixing the two overflow/blending layers.
- 下拉打开期间才抬高「发起识别」卡片层级，`--menu-bg` 提到 0.98 透明度，修复越界遮挡与底层透出。

## [5.16.1] - 2026-11-20

### Changed / 变更

- The theme toggle's sun/moon and 浅色/深色 labels are CSS-swapped from `data-theme` (animated pair, instant under reduced motion); `theme.js` only writes the attribute, so a dark system theme shows the right icon and label from first paint.
- 主题开关的日月图标与「浅色/深色」文案改由 CSS 依 `data-theme` 互换（带过渡，reduced-motion 下瞬时），`theme.js` 只写属性；深色系统主题下首屏即为正确图标与文案。

## [5.16.0] - 2026-11-20

### Added / 新增

- `POST /api/ai/tasks/refine` queues a stage-two re-refine for tasks with stored raws, and `GET /api/ai/tasks/:id/raw` returns the stored first-pass answers frame-ordered; task rows carry `source_task_id`, `refine_status`, `has_raw`, `can_refine`, computed with one aggregated read per page.
- AI 任务新增第二段接口：`POST /api/ai/tasks/refine` 为已存原文的任务入队重新整理；`GET /api/ai/tasks/:id/raw` 按帧序返回识图原文。任务行新增 `source_task_id`/`refine_status`/`has_raw`/`can_refine`（整页聚合读出）。
- The review page gained 「原文」 and 「重新整理」 controls (both gated on the server-computed flags) plus a 「整理失败」 badge; the config page renders the `ai_refine_*` group with no frontend change.
- 审核页接入「原文」「重新整理」（均由服务端字段把关）与「整理失败」徽章；配置页零前端改动渲染 `ai_refine_*` 分组。

### Changed / 变更

- An empty conditional config slot collapses entirely instead of keeping an invisible placeholder row.
- 配置页空的条件槽整槽收起，不再保留隐形占位行。
- Settings height changes animate on grid-row transitions (1fr→0fr) with collapsed content marked inert and clipping active only during the transition; instant under reduced motion.
- 配置页高度变化走 grid 行过渡（1fr→0fr），收起内容置 inert、裁剪仅在过渡期生效；reduced-motion 下瞬时。

### Fixed / 修复

- The select-menu caret no longer drifts on focus/blur: focus changes only `background-color` and the transition list is narrowed to match.
- select-menu 下拉三角不再在聚焦/失焦时漂移：焦点只改 `background-color`，过渡列表同步收窄。
- Floating menus paint a dedicated near-opaque `--menu-bg`, so page content no longer reads through them.
- 浮层菜单改用专门的近不透明 `--menu-bg`，不再透出底下内容。

## [5.15.0] - 2026-11-20

### Changed / 变更

- Toasts are glass cards with a tinted icon medallion, hover close, and a lifetime rail; errors linger 5 s, others 3 s; hover pauses, dismissal is id-keyed two-stage, the stack caps at five, `aria-live` announces, and tests pin the lifecycle.
- Toast 重做为玻璃卡片：语义色图标底座、悬停关闭、寿命进度条；错误停 5 秒、其余 3 秒；悬停暂停、按 id 两段式退场、堆叠上限 5、`aria-live` 播报，生命周期有测试钉住。

## [5.14.0] - 2026-11-19

### Added / 新增

- Task rows gained a 「删除」 action (`DELETE /api/ai/tasks/:id`) through the shared confirm dialog; a live running task is refused. The task list pages at 5 rows.
- 任务行新增「删除」（`DELETE /api/ai/tasks/:id`，走统一确认弹窗），执行中的任务由服务端拒绝；任务列表每页 5 条。

### Changed / 变更

- The review queue switched from 3-second polling to an SSE stream (`GET /api/ai/events`) with a fingerprint guard in `loadPaged` so idle pages rebuild zero DOM; polling remains as fallback and the refresh hint/buttons are removed.
- 待审队列由 3 秒轮询改为 SSE 推送（`GET /api/ai/events`），`loadPaged` 加指纹闸使空闲页零 DOM 重建；无 EventSource 退回轮询，刷新提示与按钮删除。
- Task error reasons moved from truncated inline text to a 「详情」 modal with selectable plain text.
- 任务错误原因不再截断内联，改由「详情」模态以纯文本完整展示。

## [5.13.0] - 2026-11-19

### Added / 新增

- Settings field labels carry a schema-driven 必填/选填 badge from the `required` flag.
- 设置页字段标签新增 schema 驱动的必填/选填徽章。

### Changed / 变更

- Entity names in confirm dialogs and toasts render as `.entity-chip` chips instead of «guillemets».
- 确认弹窗与 toast 里的实体名改渲染为 `.entity-chip` 芯片，不再用书名号。

### Fixed / 修复

- Switching the endpoint type no longer moves other settings rows: conditional fields sharing a `show_if` key swap in place inside per-ordinal slots.
- 切换端点类型不再带动其他配置行：共享 `show_if` 的条件字段按序位分槽、槽内原位互换。

## [5.12.0] - 2026-11-19

### Fixed / 修复

- The container runtime is Alpine with ffmpeg (plus ca-certificates, tzdata) instead of `FROM scratch`, so video AI recognition works in published images.
- 容器运行层由 `FROM scratch` 改为 Alpine + ffmpeg（含 ca-certificates、tzdata），已发布镜像里的视频 AI 识别可用。

## [5.11.0] - 2026-11-18

### Changed / 变更

- All nine native `<select>` sites mount a shared `selectMenu` Alpine component — an app-styled glass listbox with full keyboard/ARIA support — replacing the OS-drawn menu; dead native-select CSS is purged and the test `selectmenu.test.mjs` pins the contract.
- 九处原生 `<select>` 统一挂载共享 `selectMenu` Alpine 组件——应用自绘的玻璃 listbox，键盘与 ARIA 齐备；死原生 select 样式清除，`selectmenu.test.mjs` 钉住契约。

### Added / 新增

- Responsive layout: at ≤768px the sidebar becomes a hamburger drawer and data tables stack into cards via `data-label` (pinned by `TestStackedTableDataLabels`); row actions stay visible on touch, the detail page stacks and scrolls naturally, and a 1024px pass trims paddings.
- 响应式布局：≤768px 侧栏变汉堡抽屉、数据表按 `data-label` 堆叠成卡片（`TestStackedTableDataLabels` 防漏标）、触屏行操作常显、详情页堆叠后自然滚动；1024px 轻度档收窄留白。

### Fixed / 修复

- The tree sort dropdown's compact styling moved into the components layer, where it outranks the form-control base rule and actually applies.
- 树排序下拉的紧凑样式移入 components 层，层序压过表单基础规则后 2xs 紧凑外观真正生效。

## [5.10.1] - 2026-11-18

### Fixed / 修复

- Four convergence regressions patched: the tag-value update toast message, config option scanning, builder `preventDefault`, and `make fe-test`'s glob path.
- 补回四处回归：改标签值的 toast 文案、配置选项逐条遍历、构建器按钮 `preventDefault`、`make fe-test` 的 glob 路径。

### Added / 新增

- Regression tests pin the touched contracts (Go handler assertion + node:test store/paged cases).
- 为本次触及的契约补回归测试（Go 接口断言 + node:test store/分页用例）。

### Changed / 变更

- Per-field hint lines under config fields are deleted; usage copy lives in the ⓘ tooltip fed by `description`.
- 配置字段下方提示行删除；用法说明由 `description` 驱动的 ⓘ 气泡承担。

## [5.10.0] - 2026-11-18

### Changed / 变更

- Scalar design tokens landed: a seven-step type ramp, blur ramp, glow recipes, radius/transition tokens; input widths became four named tiers and table column widths and form help moved off inline styles.
- 标量设计 token 落地：七级字号阶梯、模糊阶梯、光晕配方、圆角/过渡 token；输入框宽度归为四档命名类，列宽与 form-help 离开内联样式。

## [5.9.0] - 2026-11-18

### Changed / 变更

- CSS componentized: a single `.panel` glass recipe, card/modal/toolbar/forms split into their files, `.toolbar` replacing ~10 ad-hoc flex toolbars; dead CSS purged and synonyms merged.
- CSS 组件化：玻璃面板配方单源 `.panel`，card/modal/toolbar/forms 分文件落地，约十处手写工具栏改挂 `.toolbar`；死 CSS 清除、同义类合并。

## [5.8.0] - 2026-11-18

### Changed / 变更

- JS idioms converged on shared core helpers: `confirmDelete`/`reportResultOrThrow`, `loadPaged`/`pagedList`/`clampToLastPage`, `delegate`/`createSelection`, `decodePath`/`fileDetailHref`/`readStoredJSON`/`readSortState`; a node:test harness (`make fe-test`) pins the contracts.
- JS 惯用式收进 core 共享件：`confirmDelete`/`reportResultOrThrow`、`loadPaged`/`pagedList`/`clampToLastPage`、`delegate`/`createSelection`、`decodePath` 等四族；node:test 基建 `make fe-test` 钉住契约。

### Fixed / 修复

- The file detail page keeps the user's sort across tag/group mutations (shared `API.fileDetail` + `applyDetail` path).
- 文件详情页在标签/组操作后不再丢用户排序（详情抓取共用一条路径）。

## [5.7.0] - 2026-11-18

### Changed / 变更

- The `empty` partial speaks a dict dialect and all 20 empty-state sites render from it; inline-edit cells collapsed into an `inlineEditCell` partial; dead inline styles purged.
- `empty` partial 改说 dict 方言，20 处空态全部收编；行内编辑单元格收进 `inlineEditCell` partial；死内联样式清扫。

### Fixed / 修复

- Inline edit rolls back to the pre-edit snapshot when the save is rejected.
- 行内编辑保存被拒后回滚到编辑前快照，不再恢复敲脏的实时值。

## [5.6.0] - 2026-11-18

### Fixed / 修复

- Four dark-theme hardcoded-light fixes: accent-surface text follows a new `--on-accent` token, danger hover glow and flash-toast borders mix from semantic tokens, and the select arrow became a theme-paired `--select-arrow` image token.
- 修复四处暗色主题写死浅色：accent 实底文字改用 `--on-accent` token，danger 光晕与 flash 边框改由语义色 `color-mix`，下拉箭头收进按主题配对的 `--select-arrow`。

## [5.5.0] - 2026-11-18

### Changed / 变更

- Form controls converged to single sources: one global checkbox rule, `.tag-clickable` for clickable chips, the `tagSearchField` partial for all autocomplete dropdowns, and a `sortControlsField` partial for both sort blocks.
- 表单控件归一单源：复选框一条全局规则、可点击 chip 共用 `.tag-clickable`、补全下拉统一 `tagSearchField` partial、两处排序控件收进 `sortControlsField` partial。

## [5.4.0] - 2026-11-18

### Changed / 变更

- All six pagers render from one `pager` partial on server envelope fields, with wording standardized to 「« 上一页 / 下一页 » (共 N 条)」 and one shared page-info color.
- 六处分页统一由 `pager` partial 渲染（服务端信封字段），文案归一「« 上一页 / 下一页 » (共 N 条)」、页码计数统一着色。

## [5.3.0] - 2026-11-18

### Added / 新增

- Second-round dedupe: `reportResult` absorbs ~20 toast-envelope copies, the form modal validates `required` centrally, `API.loadAllTagsSafe()` merges three fetch blocks, and `fe-check` gained a gate for uncalled partials (two dead partials removed).
- 二轮去重：`reportResult` 收编约 20 处 toast 样板、弹窗集中校验 `required`、`API.loadAllTagsSafe()` 合并三处同形拉取、`fe-check` 新增无调用 partial 门（两个死 partial 删除）。
- New `tagSearchField` and `searchForm` partials single-source the autocomplete block and the two list-page search forms; templates gained a `dict` helper for multi-parameter partial calls.
- 新增 `tagSearchField` 与 `searchForm` partial，补全块与两页搜索表单单源；模板侧新增 `dict` 多参辅助函数。

### Changed / 变更

- Creating a tag group with an empty name is blocked client-side with 「标签组名称不能为空」.
- 创建标签组留空改为本地拦截并提示「标签组名称不能为空」。

## [5.2.0] - 2026-11-18

### Added / 新增

- `make fe-check`: `node --check` over every JS file plus a two-way JS↔template reference check.
- 新增 `make fe-check`：全量 JS 语法检查 + JS↔模板双向引用一致性检查。

### Changed / 变更

- Sort controls became one shared `sortControls` component; `skipSummary` single-sourced; the review page's two polling lists merged into one `LISTS`-driven loader; search history formats sizes with the shared `formatSize`.
- 排序控件收敛到共享 `sortControls` 组件；`skipSummary` 单源；待审两张轮询表合并为 LISTS 驱动加载；搜索历史大小改用共享 `formatSize`。

## [5.1.0] - 2026-11-17

### Changed / 变更

- The settings page speaks a rule-based contract: `/api/config/schema` ships `rules`/`positional_rules`/`container_rules` with kind, role, params, hint, message and widget, replacing the old `type`/`item_type` fields.
- 设置页改用基于规则的契约：`/api/config/schema` 下发 `rules`/`positional_rules`/`container_rules`（kind/role/params/hint/message/widget），取代旧 `type`/`item_type` 字段。
- The frontend is a generic rule executor: local pre-validation through `ruleCheckers`, control effects driven by `widget`, unknown kinds ignored safely; every backend string comes from the single rule registry with zero copies.
- 前端成为通用规则执行器：`ruleCheckers` 本地预校验、控件效果由 `widget` 驱动、未知 kind 安全忽略；后端文案单源零副本。

## [5.0.0] - 2026-11-17

### Removed / 移除

- All gradient paint is gone: flat per-theme `--bg`, ambient glow circles and the stat-card specular sweep deleted, the skeleton pulses a solid fill, the favicon is flat teal; unused gradient variables removed. Glass blur, insets and grain are untouched.
- 清除全部渐变：背景改每主题纯色 `--bg`，环境光晕与扫光删除，骨架屏纯色脉冲，favicon 单色；无用渐变变量移除。玻璃模糊、inset 与噪点保持不变。
- The review enqueue card's two explanatory strings are removed; the destructive-action confirmation on the detail page stays.
- 待审页「发起识别」卡片删除两处说明文案；详情页破坏性操作的确认警告保留。

## [4.5.0] - 2026-11-16

### Changed / 变更

- The theme switched from indigo to teal (light `#0d9488`, dark `#2dd4bf`); hardcoded colors moved onto `--accent-*`/`--glow-*` variables so re-theming touches `variables.css` only.
- 主题由靛紫换为青碧（亮 `#0d9488`、暗 `#2dd4bf`）；硬编码色改引 `--accent-*`/`--glow-*` 变量，换主题只改 `variables.css`。

### Added / 新增

- Glass material completed per the design spec: layered background blobs, inset edge in `--glass-shadow`, a global grain overlay, and a hover specular sweep, with reduced-transparency and no-blur fallbacks.
- 按设计规格补齐玻璃材质：背景多层色斑、`--glass-shadow` 内嵌 inset、全局噪点层与 hover 扫光，含降低透明度/无模糊降级。

## [4.4.2] - 2026-11-16

### Changed / 变更

- The settings card and field markup moved into `config_group`/`config_field` partials and the collapse state into a `configGroup` Alpine component (same storage key); a new settings block is now a schema registration plus one template line.
- 设置页卡片与字段模板收进 `config_group`/`config_field` partial，折叠状态归 `configGroup` 组件（存储键不变）；新增配置板块只需注册 schema 加一行模板。

## [4.4.1] - 2026-11-16

### Fixed / 修复

- `make docker-build` failed copying `/usr/share/zoneinfo` from a tzdata-less builder; the builder now installs tzdata, and containers should pass `-e TZ=Asia/Shanghai`.
- `make docker-build` 在拷贝 `/usr/share/zoneinfo` 处失败（builder 无 tzdata）；现由 builder 安装 tzdata，部署容器加 `-e TZ=Asia/Shanghai`。

### Changed / 变更

- The 「高级 / 自定义配置」 card is removed from the settings page; unknown keys stay readable/writable through the API and CLI.
- 设置页删除「高级 / 自定义配置」卡片；未注册键仍走 API 与 CLI。
- 「恢复默认」 became one confirmed, local, per-group button in the card footer; the per-field key chip and default/range hint line are removed.
- 「恢复默认」改为分组级按钮（确认后本地重置，不保存不落库）；字段行键名 chip 与默认/范围提示行删除。

## [4.4.0] - 2026-11-16

### Added / 新增

- `GET /api/config/schema` answers the whole settings page in one read: fields, declared constraints, live values, `invalid`/`invalid_reason` for stored-but-illegal values, and masked secrets (`has_value` only). `POST /api/config/group` saves one group all-or-nothing with per-key `failures`.
- `GET /api/config/schema` 一次读出整页配置：字段、声明约束、实时取值、非法值标记与原因、secret 掩码（只回 `has_value`）；`POST /api/config/group` 分组全有全无保存并逐键返回失败。
- The settings page is rebuilt schema-driven: per-type controls, ⓘ tooltips, collapsible group cards with invalid-count badges, a regex row editor for `scan_exclude`, and per-group save with rejected fields marked by key.
- 设置页改由 schema 驱动重建：按类型渲染控件、ⓘ 提示、可折叠分组带非法计数徽标、`scan_exclude` 正则行编辑器、分组级保存且按键标出非法字段。

### Changed / 变更

- `GET /api/config` items carry `description`; `?unknown=1` lists only registry-unknown keys via service filters; registered secret values are masked in the list view.
- `GET /api/config` 条目新增 `description`；`?unknown=1` 经服务层过滤只列未注册键；已注册 secret 值在列表视图掩码。
- Known keys are edited only through their schema group; the advanced area holds unknown keys; an untouched secret survives a group save (server treats omission as leave-unchanged).
- 已知键只经各自 schema 分组编辑；高级区只列未注册键；未改动的 secret 在分组保存后保留（服务端把省略视为不变）。

## [4.3.0] - 2026-11-14

### Added / 新增

- Seven AI endpoints under `/api/ai`: task create/list/retry and suggestion list/update/approve/reject.
- `/api/ai` 分组新增 7 个接口：任务创建/列表/重试，建议列表/修改/通过/拒绝。
- `POST /api/ai/tasks` takes repeatable `paths` or one `dir` (+`recursive`, optional `force`) and answers `{queued, skipped}`; it only enqueues — recognition runs in a background worker started with the server, whose start sweep marks orphaned `running` rows 重启中断.
- `POST /api/ai/tasks` 接受可重复 `paths` 或单个 `dir`（配 `recursive`、可选 `force`），返回 `{queued, skipped}`；只入队，识别由随服务启动的后台 worker 执行，启动清扫把遗留 running 行标为 重启中断。
- `GET /api/ai/tasks` and `GET /api/ai/suggestions` list pages with status filters; each suggestion keeps the model's original wording and the reviewer's final values side by side; approve/reject take repeatable `ids` and report per-row `{id, msg}` failures without dragging the batch down.
- 任务与建议分页列表接口（状态过滤）；建议同时携带模型原样输出与审核者终值；批量通过/拒绝逐条上报 `{id, msg}` 失败、不拖垮整批。
- New 「待审队列」 page at `/review`: enqueue card (directory, recursive, force), auto-refreshing task table with per-row retry, and a suggestion table with checkboxes, inline editing, and batch approve/reject.
- 新增 `/review` 待审队列页：发起识别卡片（目录、递归、强制重跑）、自动刷新并可逐行重试的任务表、支持勾选/行内编辑/批量通过拒绝的建议表。
- The config page gained an 「AI 识别」 card for `ollama_url`, `ollama_model`, `ai_frame_interval`, `ai_frame_diff_threshold` and `ai_max_frames`, with load-gated saving.
- 配置页新增「AI 识别」卡片（识图地址/模型、抽帧间隔/阈值/最大帧数），保存以读取完成为前提。
- File tree rows and the detail page render AI status badges (识别中/待审/AI 通过/识别失败); indexed media rows gained checkboxes with a batch 「识别选中」 button, and the detail page offers 「AI 识别」/「重新识别」 with an optimistic badge update.
- 文件树与详情页渲染 AI 状态徽章（识别中/待审/AI 通过/识别失败）；已索引媒体行新增勾选与批量「识别选中」按钮；详情页提供「AI 识别」/「重新识别」并乐观更新徽章。

### Changed / 变更

- `FileItem` and `FileTreeNode` gained the optional `ai_status` key (`omitempty`); no existing key changed.
- `FileItem`/`FileTreeNode` 新增可选 `ai_status`（`omitempty`），既有键不变。

## [4.2.5] - 2026-11-13

### Changed / 变更

- File detail and tag-group wildcard paths share one normalizer that strips gin's leading slash before URL-decoding; regression tests cover both endpoints.
- 文件详情与标签组通配路径共用同一个规范化函数，在 URL 解码前剥离 gin 添加的前导斜杠；两个端点补回归测试。

## [4.2.4] - 2026-11-12

### Added / 新增

- New 「随机打标」 page at `/files/recommend`: draws a random file and opens the full tagging UI in place, with a scope selector (待完成打标/尚无标签/全部文件), 换一个, and pool/remaining/shown readout; already-shown files are remembered in `sessionStorage` (cap 500) and skipped until the pool exhausts.
- 新增「随机打标」页 `/files/recommend`：随机抽文件就地完整打标，带范围选择（待完成打标/尚无标签/全部文件）、「换一个」与池量/剩余/已推荐显示；本次已推荐记入 `sessionStorage`（上限 500）并跳过，直至候选耗尽后重开。
- `GET /api/files/random?scope=&exclude=` returns the pick plus `pool_total`, `remaining`, `exhausted`; an empty scope answers `ok` with `file:null`. Integration tests cover the endpoint.
- 新增 `GET /api/files/random?scope=&exclude=`，返回抽中文件与 `pool_total`/`remaining`/`exhausted`；空范围回 `ok` + `file:null`。配集成测试。

### Changed / 变更

- The detail component takes a recommend flag; `/files/recommend` and `/files/detail/*path` share one template and one JS module.
- 详情页组件新增 recommend 标志，`/files/recommend` 与 `/files/detail/*path` 共用同一模板与 JS 模块。

## [4.2.3] - 2026-11-12

### Fixed / 修复

- File tree lazy expansion works again: the re-render hook watched the never-changing `treeHtml` method; it now watches `tree`, `sortField` and `sortOrder`.
- 文件树懒加载恢复：重渲染钩子原盯永不变化的方法 `treeHtml`，改盯 `tree`/`sortField`/`sortOrder`。
- The config export link points at `/api/export` (the old `/export` 404s).
- 导出链接改指 `/api/export`（原 `/export` 404）。
- The `FilesystemRoutes` smoke test scans inside the temporary workspace, matching the core's path basis.
- `FilesystemRoutes` smoke 测试改在临时工作目录内扫描，对齐核心层路径基准。

### Changed / 变更

- Dockerfile base image bumped to `golang:1.25-alpine` (the 1.24 image pins `GOTOOLCHAIN=local` and fails the build).
- Dockerfile 基础镜像升为 `golang:1.25-alpine`（1.24 镜像锁 `GOTOOLCHAIN=local` 会构建失败）。

## [4.2.2] - 2026-11-11

### Fixed / 修复

- DELETE endpoints (`/api/files/tag`, `/api/files/group/:id`, `/api/tags/values/:id`) read parameters from the URL query again; `c.PostForm` never parses a DELETE body, which had silently broken untagging, group removal, and value removal.
- DELETE 接口（`/api/files/tag`、`/api/files/group/:id`、`/api/tags/values/:id`）恢复从 URL query 取参；`c.PostForm` 不解析 DELETE body，此前取消打标/删组/删预设值全部静默失败。
- Wildcard routes strip the leading slash gin adds to `c.Param("path")`, restoring the file detail and tag group pages.
- 通配路由剥掉 gin 给 `c.Param("path")` 附加的前导斜杠，详情页与标签组页恢复。

### Added / 新增

- First WebUI API integration tests: DELETE parameter contract, wildcard path resolution, and a smoke net over every registered `/api` route.
- WebUI API 首批集成测试：DELETE 参数契约、通配路径解析、覆盖全部 `/api` 路由的 smoke 防护网。

## [4.2.1] - 2026-08-29

### Fixed / 修复

- Tag management page right panel no longer overflows its card background when viewport height is short.
- 标签管理页面右侧面板在视口高度较小时不再超出卡片背景。

## [4.2.0] - 2026-08-29

### Fixed / 修复

- `HandleTagFile`/`HandleUntagFile` no longer silently fall back to the default group when a specified group fails; the error is returned.
- `HandleTagFile`/`HandleUntagFile` 指定标签组失败时不再静默回退默认组，错误返回给用户。
- `HandleRemoveTag` deletes by tag ID instead of name, avoiding cross-category same-name deletion.
- `HandleRemoveTag` 按标签 ID 删除而非名字，避免跨分类同名误删。
- `HandleRemoveCategory`, `HandleAddTag`, `HandleListTags` use `FindByID` instead of loading all categories.
- `HandleRemoveCategory`、`HandleAddTag`、`HandleListTags` 改用 `FindByID`。

### Changed / 变更

- Tag path building loads only the needed tags (target + ancestors) in detail, search, and flat list.
- 标签路径构建只加载所需标签（目标 + 祖先）。
- Search uses SQL-level pagination (`SearchByQueryPaged`) instead of in-memory slicing.
- 搜索改用 SQL 层分页（`SearchByQueryPaged`）。

## [4.1.0] - 2026-08-29

### Changed / 变更

- The file tree builds from the database on load; unindexed files are discovered lazily per directory expansion via `GET /api/files/expand?dir=xxx` (backed by `file.Service.ExpandDir()`).
- 文件树从数据库构建；未索引文件在展开目录时经 `GET /api/files/expand?dir=xxx` 懒加载（`file.Service.ExpandDir()`）。

## [4.0.0] - 2026-08-28

### Changed / 变更

- HTTP layer migrated from `net/http` to Gin with route groups, Logger and Recovery middleware; CLI flags now parse with cobra.
- HTTP 层从 `net/http` 迁移到 Gin（路由分组、Logger、Recovery）；命令行参数改用 cobra。

## [3.3.0] - 2026-08-16

### Added / 新增

- Directory rows show a nested done/total counter (e.g. 「✓2/4」) aggregating the whole subtree.
- 目录行显示子树聚合的已完成/总数计数（如「✓2/4」）。

## [3.2.9] - 2026-08-16

### Changed / 变更

- The two tag-tree drag zones are side by side in one fixed row above the scrolling list instead of stacked around the tree.
- 标签树两个拖拽区域并排固定在滚动列表上方一行，不再上下分列随树滚动。

## [3.2.8] - 2026-08-16

### Changed / 变更

- Only the tag list/tree area scrolls on the tag page; the controls row and inline-add form stay fixed.
- 标签页只有列表/树区域滚动，控件行与内联添加表单固定。

## [3.2.7] - 2026-08-16

### Fixed / 修复

- The `tagSearch` component gained an optional `reset` getter; the file detail add-tag input clears after a successful add.
- `tagSearch` 组件新增可选 `reset` getter；文件详情加标签输入框在添加成功后清空。

## [3.2.6] - 2026-08-16

### Fixed / 修复

- Media elements bind `src`/`type` directly, so switching video files actually reloads; sidebar `x-for` expressions got null guards.
- 媒体元素直接绑定 `src`/`type`，切换视频文件真正重载；侧栏 `x-for` 表达式加 null 守卫。

## [3.2.5] - 2026-08-16

### Fixed / 修复

- The tag page inline-add form listens for `tag-selected` on the `x-data` root (where `tagSearch` dispatches), so parent-tag selection works.
- 标签页内联添加表单在 `x-data` 根元素监听 `tag-selected`（事件派发处），父标签选择恢复生效。

## [3.2.4] - 2026-08-16

### Fixed / 修复

- The modal store normalizes `readonly`/`required` to explicit booleans, so Alpine no longer coerces `undefined` to a truthy `""` and locks every field.
- 弹窗 store 把 `readonly`/`required` 规范化为显式布尔，Alpine 不再把 `undefined` 强转成真值 `""` 锁死所有字段。

## [3.2.3] - 2026-08-16

### Fixed / 修复

- Inline edit compares against the init-time original value, so save actually fires.
- 行内编辑与初始化时的原值比较，保存真正发起。

## [3.2.2] - 2026-08-16

### Fixed / 修复

- Tag preview chips align with the 标签 label in the detail info table.
- 文件详情信息表的标签预览芯片与「标签」垂直对齐。
- `onTagPicked` no longer double-reads `evt.detail`.
- `onTagPicked` 不再重复取 `evt.detail`。
- Toggling 标记完成 immediately syncs the sidebar ✓ badge.
- 切换「标记完成」实时同步侧栏 ✓ 徽标。

## [3.2.1] - 2026-08-16

### Added / 新增

- The WebUI version constant lives in `cmd/webui/constant.WebuiVersion`.
- WebUI 版本常量集中于 `cmd/webui/constant.WebuiVersion`。

### Fixed / 修复

- The detail sidebar and content panel scroll independently; the outer `.main` no longer scrolls.
- 详情页侧栏与内容面板独立滚动，外层 `.main` 不再滚动。

## [3.2.0] - 2026-08-16

### Added / 新增

- Tag tree collapse carets with state persisting across re-renders, plus 全部折叠/全部展开 buttons.
- 标签树新增折叠三角（状态跨重渲染保持）与「全部折叠/全部展开」按钮。

## [3.1.0] - 2026-08-16

### Changed / 变更

- Tag tree drag is target-highlight mode: the DOM never mutates mid-drag, hovering highlights the drop parent, and fixed zones handle root drops and cancellation.
- 标签树拖拽改为目标高亮模式：拖动过程 DOM 零变动，悬停高亮落点父节点，根层放置与取消走固定区域。

## [3.0.3] - 2026-08-16

### Changed / 变更

- The drag insertion indicator became a 4px accent line, and a 「拖到这里取消移动」 zone below the tree reverts a move without an API call.
- 拖拽落点指示改为 4px 主色细线，树下新增「拖到这里取消移动」区，拖入即撤销且不发起 API。

## [3.0.2] - 2026-08-16

### Fixed / 修复

- The drag handle is always visible and every node renders an empty children drop zone, so tags can be dragged onto leaves.
- 拖拽把手常显、每个节点渲染空子列表放置区，可把标签拖成叶子的子标签。

## [3.0.1] - 2026-08-16

### Fixed / 修复

- Drag drop targets resolve from SortableJS `evt.to` (the list entered) instead of `elementFromPoint`, so dropping into the root list makes a tag top-level.
- 拖拽落点改按进入的列表（SortableJS `evt.to`）判定而非坐标命中，放入根列表即成为顶级标签。

## [3.0.0] - 2026-08-16

### Changed / 变更

- Full refactor onto Alpine.js 3.14 + SortableJS 1.15 (vendored, no build step): declarative components on every page, Alpine stores for toast/confirm/modal, shared `tagSearch`/`inlineEdit`; UI unchanged.
- WebUI 全面重构到 Alpine.js 3.14 + SortableJS 1.15（本地 vendor、无构建）：各页面声明式组件化，toast/confirm/modal 改 Alpine store，`tagSearch`/`inlineEdit` 抽共享件；UI 外观不变。

### Fixed / 修复

- Creating a tag group no longer fails on gorm's ErrRecordNotFound being treated as fatal.
- 创建标签组不再因 gorm ErrRecordNotFound 被误判致命而失败。

## [2.2.0] - 2026-08-15

### Added / 新增

- Mark files as tagging-done: `POST /api/files/done`, the detail toggle button, tree 「已完成」 badge and sidebar ✓; `tag_done` joins `FileItem`/`FileTreeNode`.
- 打标完成标记：`POST /api/files/done`、详情页切换按钮、树「已完成」徽标与侧栏 ✓；`FileItem`/`FileTreeNode` 新增 `tag_done`。

## [2.1.1] - 2026-07-12

### Fixed / 修复

- File tree items no longer stay invisible under the stagger rule (missing `animation` on `.tree-file`/`.tree-dir`).
- 补上 `.tree-file`/`.tree-dir` 缺失的 `animation`，文件树不再整列隐形。

### Added / 新增

- Shared utilities land in `core/utils.js` and `core/sort-controls.js`: `clearChildren`, `staggerChildren`, `initSortControls`, `API.getAllPages`, `API.loadAllTags`, `API.onError`, and `GET /api/tags/values/batch` (N requests → 1 on the tag page).
- `core/utils.js` 与 `core/sort-controls.js` 落地共享工具：`clearChildren`、`staggerChildren`、`initSortControls`、`API.getAllPages`、`API.loadAllTags`、`API.onError`，新增 `GET /api/tags/values/batch`（标签页 N 次请求降为 1 次）。

### Changed / 变更

- Search builder initialization moved to a configuration pattern, fixing the lost autocomplete on restored history inputs.
- 搜索构建器初始化改配置模式，修复历史恢复输入框丢失自动补全的竞态。
- Error handling standardized on `.finally()` + `.catch(API.onError)`; raw `fetch()` calls replaced with the `API` wrapper.
- 错误处理统一 `.finally()` + `.catch(API.onError)`；raw `fetch()` 改走 `API` 封装。

### Removed / 移除

- Ten dead legacy stub functions deleted.
- 删除十个废弃遗留桩函数。

## [2.0.3] - 2026-07-12

### Added / 新增

- SVG favicon served with the correct `image/svg+xml` content type.
- SVG 网站图标，静态服务正确返回 `image/svg+xml`。

## [2.0.2] - 2026-07-12

### Fixed / 修复

- The detail TOC sidebar no longer overlaps the page title and scrolls independently.
- 详情页 TOC 侧栏不再遮挡标题，且可独立滚动。

## [2.0.1] - 2026-07-12

### Fixed / 修复

- Sticky page title with glass background; sidebar nav switched to pill-style active tabs.
- 页标题 sticky 固定 + 玻璃底；侧栏导航改胶囊激活态。

## [2.0.0] - 2026-07-12

### Added / 新增

- Glassmorphism theme across all components, a dark/light toggle with localStorage and system preference, CSS Layers, ambient radial glows, and an indigo accent replacing steel blue.
- 玻璃拟态主题覆盖全组件，深浅色切换（localStorage + 跟随系统），CSS Layers，环境径向光晕，强调色由钢蓝改靛蓝。

### Changed / 变更

- Global radius raised to 8px; background switched to a multi-stop gradient; buttons, inputs, and scrollbars re-styled in the glass language.
- 全局圆角升至 8px；背景改多段渐变；按钮、输入框、滚动条统一玻璃语言。

## [1.3.0] - 2026-07-12

### Added / 新增

- Structured query builder for search: file name, tag, tag value, size, extension, and date conditions with AND/OR and nested groups; `POST /api/search` now takes the `query` JSON (breaking change: `include`/`exclude`/`logic` removed); history restores full builder state.
- 搜索结构化条件构建器：文件名、标签、标签值、大小、扩展名、日期，AND/OR 与嵌套分组；`POST /api/search` 改收 `query` JSON（不兼容变更：移除 `include`/`exclude`/`logic`）；历史可恢复完整构建器状态。

## [1.2.7] - 2026-06-01

### Added / 新增

- `POST /api/search` JSON endpoint with pagination, tag autocomplete on both inputs, result paging, and a localStorage search history (max 10) rendered as chips.
- `POST /api/search` JSON 端点：分页搜索、双输入框标签自动补全、结果翻页、localStorage 搜索历史（最多 10 条）芯片展示。

### Changed / 变更

- The search page became AJAX client-side rendering; the server-side search handler was replaced by `api/search.go`, leaving the handler layer a pure template shell.
- 搜索页改 AJAX 客户端渲染；服务端搜索 handler 由 `api/search.go` 替代，handler 层成为纯模板壳。

## [1.2.6] - 2026-05-17

### Changed / 变更

- Tag page sidebar became a category filter list with counts; the category dropdown was removed.
- 标签页侧栏改为带计数的分类筛选列表，移除分类下拉。
- Tag page inline styles moved to their CSS files; dead tree CSS removed; panels gained entrance animation.
- 标签页内联样式迁入 CSS 文件，死树样式清除，面板加入场动画。
- File tree sorting now orders directories at each level with a name tiebreaker; sort state persists via sessionStorage; detail navigation between files updates in place via the History API; missing files show a dedicated empty state.
- 文件树目录参与层级排序（名称作次级键）；排序状态 sessionStorage 持久化；同目录切换文件经 History API 原地更新；文件不存在显示专门空态。

## [1.2.5] - 2026-05-17

### Added / 新增

- File list sorting on the tree page (client-side per level) and detail sidebar (server-side `?sort=&order=`), with a field dropdown and order toggle.
- 文件列表排序：树页面客户端层级排序、详情侧栏服务端 `?sort=&order=`，字段下拉 + 方向切换。
- The file info card's tag preview and count refresh after tag CRUD; sidebar file items fade in staggered.
- 标签 CRUD 后文件信息卡预览区与计数同步刷新；侧栏文件项依次淡入。

## [1.2.4] - 2026-05-17

### Fixed / 修复

- Buttons next to full-size inputs no longer use `btn-sm` (height mismatch); the import browse button aligns with its input.
- 与正常尺寸输入框相邻的按钮去掉 `btn-sm`（高度不齐）；导入浏览按钮与输入框对齐。

## [1.2.3] - 2026-05-17

### Changed / 变更

- The groups page became click-to-edit rename with only 删除 left as a row action.
- 标签组页组名改为点击单元格编辑，行操作只留「删除」。

## [1.2.2] - 2026-05-17

### Changed / 变更

- Confirm messages use literal `«` `»` characters instead of HTML entities.
- 确认消息直接用 `«` `»` 字符，不再经 HTML 实体。

## [1.2.1] - 2026-05-17

### Fixed / 修复

- `showConfirm` decodes HTML entities before setting text.
- `showConfirm` 先解码 HTML 实体再设置文本。

## [1.2.0] - 2026-05-17

### Changed / 变更

- All frontend JS rebuilt on `createElement` — zero innerHTML string concatenation — with new `createEl`, `makeEmptyState`, `makePagination`, `makeActionBtn` helpers and 13 page files refactored; tree rendering appends DOM directly.
- 前端 JS 全面改 `createElement` 构建（零 innerHTML 拼接），新增 `createEl`、`makeEmptyState`、`makePagination`、`makeActionBtn` 工具，13 个页面文件重构；树渲染直接追加 DOM。

## [1.1.1] - 2026-05-17

### Changed / 变更

- Inline edit rewritten around a permanent `<input readonly>`: click to edit, no DOM replacement, no layout shift; applied to category, tag value, and group rename, dropping their per-row edit buttons.
- 行内编辑改为常驻 `<input readonly>`：点击即编辑、不换 DOM、无排版跳动；应用于分类、标签值、组重命名并去掉对应行内编辑按钮。
- The redundant 「详情」 button is gone next to indexed tree files (the name already links).
- 已索引文件行去掉冗余「详情」按钮（文件名本身即链接）。

## [1.1.0] - 2026-05-17

### Changed / 变更

- A global singleton form modal (`Modal.show`) replaced innerHTML editing across all 6 CRUD modules; `makeEditable` brought click-to-edit to single-field cells; all forms submit via AJAX with zero page reloads; the detail page reloads only groups + tags after mutations.
- 全局单例表单弹窗（`Modal.show`）替代 6 个 CRUD 模块的 innerHTML 编辑；`makeEditable` 提供单字段点击编辑；全部表单 AJAX 提交零刷新；详情页变更后只刷新标签组与标签。
- Tag preset values and group creation moved from `prompt()`/inline forms to the modal.
- 标签预设值与创建标签组从 `prompt()`/内联表单改走弹窗。

### Fixed / 修复

- DELETE endpoints moved their parameters to the URL query (Go ignores DELETE bodies).
- DELETE 接口参数改走 URL query（Go 不解析 DELETE body）。

## [1.0.1] - 2026-05-17

### Changed / 变更

- Static assets reorganized: CSS split into core/layout/components, JS into core/pages, and `core/utils.js` extracts six shared helpers.
- 静态资源重组：CSS 分 core/layout/components，JS 分 core/pages，`core/utils.js` 提取六个共享工具函数。

## [1.0.0] - 2026-05-17

### Added / 新增

- `api/` package: 29 RESTful `/api/...` endpoints (categories, tags, tag values, files, config, export) with a consistent `{ok,msg}` envelope; per-page JS controllers and a shared `API` fetch wrapper + toast.
- 新增 `api/` 包：29 个 RESTful `/api/...` 端点（分类、标签、标签值、文件、配置、导出），统一 `{ok,msg}` 信封；各页面 JS 控制器 + 共享 `API` 封装与 toast。

### Changed / 变更

- Handler/API separation: page handlers render empty shells, all data access moved to `api/`; templates dropped server-side rendering (~1000 lines); CRUD routes became RESTful by HTTP method.
- 前后端分离：页面 handler 只渲染空壳，数据访问全部移入 `api/`；模板移除服务端渲染（约千行）；CRUD 路由改 RESTful HTTP 方法分发。

### Removed / 移除

- Five data-handling handler files, the flash/redirect error passing, and four server-side sub-templates.
- 删除五个数据处理 handler 文件、flash/redirect 错误传递与四个服务端子模板。

## [0.5.1] - 2026-05-17

### Changed / 变更

- All POST submissions moved from POST-Redirect-GET to `fetch()` + JSON `respond()`; the URL-param flash system and `_return`/`ajax=1` template hacks are deleted; the category list refreshes via `?partial=list`.
- 所有 POST 提交从 POST-Redirect-GET 迁移到 `fetch()` + JSON `respond()`；删除 URL 参数 flash 系统与 `_return`/`ajax=1` 模板补丁；分类列表经 `?partial=list` 局部刷新。

### Fixed / 修复

- Non-ASCII flash text no longer breaks cookie encoding.
- 非 ASCII flash 文本不再引发 cookie 编码错误。

## [0.5.0] - 2026-05-17

### Added / 新增

- Editorial redesign: steel-blue palette, serif/sans typography, split static CSS, staggered card reveals, toast system, custom confirm modal, dual-panel tag page with drag re-parenting, hover-revealed row actions, enhanced empty states, `Ctrl+K` search focus.
- Editorial 风格重设计：钢笔墨蓝色系、衬线/黑体排版、静态 CSS 分模块、卡片依次渐入、toast 通知、自定义确认弹窗、标签页双面板 + 拖拽改父级、悬停显示行操作、强化空态、`Ctrl+K` 聚焦搜索。

### Fixed / 修复

- Static file route fixed for Go 1.22+ path parameters.
- 静态文件路由适配 Go 1.22+ 路径参数语法。

## [0.4.5] - 2026-05-05

### Added / 新增

- Focus returns to the add-tag input after tagging; directory rows show an aggregated tag-count badge; unsupported video formats show a notice instead of a broken player.
- 加标签后焦点回到输入框；目录行显示聚合标签数徽章；不支持的视频格式显示提示而非空播放器。

### Changed / 变更

- Tree expand/collapse persists via sessionStorage; the tag search input clears `tag_id` on typing and auto-selects the first candidate on Tab.
- 目录树展开状态 sessionStorage 持久化；标签搜索输入时清 `tag_id`、Tab 自动选第一候选。

## [0.4.4] - 2026-05-05

### Changed / 变更

- Tag CRUD became AJAX with partial DOM replacement (scroll preserved); detail tag edits sync the preview strip and count.
- 标签 CRUD 改 AJAX + DOM 局部替换（保持滚动位置）；详情页标签编辑同步预览区与计数。

### Fixed / 修复

- Flat view shows full tag paths; deletion keeps category/view URL params; detail tags dedupe by display text and show parent paths; template-escaped pagination callbacks fixed.
- 平铺视图显示完整标签路径；删除保留 URL 筛选参数；详情标签按展示文本去重并显示父路径；模板转义导致的分页回调失效修复。

## [0.4.3] - 2026-05-05

### Changed / 变更

- Button CSS tidied: `.btn` base, `.btn-xs`, `.badge`, hover states for all variants.
- 按钮样式整理：`.btn` 基类、`.btn-xs`、`.badge`、各变体 hover 态。

## [0.4.2] - 2026-05-05

### Added / 新增

- The add-tag form preselects the category from `?category_id` and loads parent options.
- 添加标签表单按 `?category_id` 预选分类并加载父标签选项。

### Fixed / 修复

- `Preload("Category")` restored in the tree finders (blank category names in tree view).
- 树形查询恢复 `Preload("Category")`（修复树视图分类名为空）。

## [0.4.1] - 2026-05-05

### Added / 新增

- Tag-count badges in the file tree and the detail sidebar.
- 文件树与详情侧栏的标签数徽章。

## [0.4.0] - 2026-05-05

### Added / 新增

- Tag groups: detail-page group tabs, the `/files/groups/{path}` management page, AJAX create/rename/delete, and `group_id`-scoped tag/untag.
- 标签组：详情页组 Tab、`/files/groups/{path}` 管理页、AJAX 建组/改名/删组、打标/去标按 `group_id` 限定。

### Fixed / 修复

- Adapted to the core `FileTag` → `TagGroupTag` refactor, adding `UpdateTagValue`.
- 适配核心 `FileTag` → `TagGroupTag` 重构，新增 `UpdateTagValue`。

## [0.3.0] - 2026-05-04

### Added / 新增

- Shared partials (`pagination`, `empty`, `tagBadge`), a shared JS lib (`flashMsg`, `confirmAction`, `setupTagSearch` with keyboard navigation), server-preloaded `allTags`, and `cat`/`cid` fields on `/api/tags`.
- 共享 partial（`pagination`/`empty`/`tagBadge`）、共享 JS 库（`flashMsg`、`confirmAction`、带键盘导航的 `setupTagSearch`）、服务端预载 `allTags`、`/api/tags` 附 `cat`/`cid` 字段。

### Changed / 变更

- All pages parse all partials and switched their pagination/empty states/datalists to the shared components; embed directive extended to `templates/partials/`.
- 各页面统一解析全部 partial，分页/空态/datalist 改用共享组件；embed 指令扩到 `templates/partials/`。

## [0.2.1] - 2026-05-04

### Added / 新增

- A custom filtered tag dropdown (replacing `<datalist>`), searchable parent selectors with tag-path display, quick-add child in tree view, and a redesigned detail tag table with inline value editing.
- 自定义过滤标签下拉（替代 `<datalist>`）、可搜索父标签选择器（路径展示）、树视图快速加子标签、详情页标签表重做支持行内改值。

### Changed / 变更

- The tag page defaults to tree view; `Redirect()` preserves filter state via the `_return` field; repository queries preload Category/Parent.
- 标签页默认树形；`Redirect()` 经 `_return` 保留筛选状态；仓储查询预加载 Category/Parent。

### Fixed / 修复

- Category dropdown selection, edit-value duplicates, pagination/form reload breaks, video reset on tagging, spaced file paths, and flash param accumulation.
- 修复分类下拉选中态、改值产生重复、分页/表单整页刷新、打标导致视频重置、含空格路径、flash 参数累积。

## [0.2.0] - 2026-05-04

### Removed / 移除

- The attribute module (`handlers/attribute.go`, its template, routes, nav entry).
- 移除属性模块（handler、模板、路由与导航入口）。

### Added / 新增

- Tag tree hierarchy with a flat/tree toggle, parent-tag dropdowns, `GET /api/tags`, tag preset value management, value-aware file tagging (`标签:值`), and a category filter dropdown on the tag list.
- 标签树层级 + 平铺/树形切换、父标签下拉、`GET /api/tags`、标签预设值管理、带值打标（`标签:值`）、标签列表分类筛选下拉。

### Fixed / 修复

- `scan_exclude` respected in the tree view; category inline-edit save, double WriteHeader warnings, and recursive template errors.
- 树视图遵循 `scan_exclude`；修复分类行内编辑保存、重复 WriteHeader 告警与递归模板错误。

## [0.1.1] - 2026-05-04

### Added / 新增

- The directory tree file list (collapsible, indexed/unindexed markers), `webui.hide_extensions` config, an import file picker, a tree cache in `.tagfile/webui_tree.json`, inline edit + search on list pages, a rename form, and the detail-page directory sidebar.
- 目录树文件列表（可折叠、索引状态标记）、`webui.hide_extensions` 配置、导入文件选择器、`.tagfile/webui_tree.json` 树缓存、列表页行内编辑与搜索、重命名表单、详情页目录侧栏。

### Changed / 变更

- Tagging moved to the path-based detail page `/files/detail/{path...}`; the flat table list was dropped.
- 打标操作迁到路径制详情页 `/files/detail/{path...}`；移除平铺表格列表。

### Fixed / 修复

- Flash messages encode correctly; media files stream with HTTP Range (seeking works).
- 修复 flash 消息编码；媒体支持 HTTP Range 拖动进度。

## [0.1.0] - 2026-05-03

### Added / 新增

- The `cmd/webui/handlers/` package, a dedicated file detail route with inline media playback, `GET /files/raw`, and `--source`/`--addr` flags.
- 新增 `cmd/webui/handlers/` 包、文件详情独立路由（内联播放）、`GET /files/raw`、`--source`/`--addr` 参数。

### Changed / 变更

- `main.go` (900 lines) split into a 9-file handlers package; pagination set to 10/page with a clamping fix; shared helpers extracted.
- `main.go`（900 行）拆为 9 文件的 handlers 包；分页每页 10 条并修复钳制 bug；提取共享 helper。
