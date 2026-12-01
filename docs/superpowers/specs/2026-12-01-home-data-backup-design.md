# 数据导出迁到主页 + 版本备份文件名

## Intent

系统配置页末尾的「数据导出」卡片和配置项混在一起，但它属于日常维护动作，不在「改配置」的心智里。把它搬到首页，并让启动时的自动备份在文件名里带上版本号，翻目录时不用再打开日志才知道是哪次升级。

## Goals

- 首页在「常用工作流」之后新增一张「数据备份」卡片：说明文字 + `导出 SQL 文件` 按钮（沿用 `GET /api/export`），并加进左侧「页面目录」。
- 配置页删除「数据导出」卡片和左栏对应导航项，其余配置分区不动。
- `backupDBIfNeeded` 的备份文件名改为 `tagfile.db.bak.<旧版本>-<新版本>.<时间戳>`，例：`tagfile.db.bak.0.17.6-0.17.7.20261201_144215`。
- 读取版本文件时 `TrimSpace`，避免尾随换行导致版本比较或文件名异常。

## Non-goals

- 不新增数据库导入/恢复功能。
- 不改 `/api/export` 的响应、导出内容或鉴权。
- 不动首页已有的「扫描与导入」卡片与文件导入链路。

## Constraints

- 首页按 `data-section` + `sectionNav` 的既有约定接滚动定位，新卡片要有锚点 `home-backup`。
- 面板纪律：卡片是内容区，说明与按钮都留在卡片内，不另套面板。
- 测试只断言渲染后的 DOM 与真实文件行为，不做源文本扫描。
- 版本号变更按 `AGENTS.md` 同步 changelog 与常量：core `0.17.7`（`docs/CHANGELOG.md`）、webui `6.4.10`（`docs/CHANGELOG_webui.md`）。

## Approaches

1. **独立卡片 + 目录项（选用）**：与原来配置页形态一致，说明文字保留，首页目录能直达。
2. 工作流卡：更紧凑，但「导出备份」不是一条工作流，说明文字也没地方放。
3. 并入「扫描与导入」：文件导入和数据库导出语义不同，容易误读。

选 1。

## Decisions

- 卡片结构：`<div class="card" id="home-backup" data-section>`，标题「数据备份」，说明「将数据库导出为 SQL 文件，可用于备份或迁移。」，按钮沿用 `icon download` + `btn btn-default`。
- 页面目录项：`(dict "ID" "home-backup" "Label" "数据备份")`，排在「常用工作流」之后。
- 配置页：删卡片与 `.config-nav` 里的「数据导出」条目；`config-card-export` 的 `scroll-margin` 等选择器一并清理。
- 备份文件名：`fmt.Sprintf("%s.bak.%s-%s.%s", dbPath, prev, cur, ts)`；`prev` 取 `strings.TrimSpace` 后的版本文件内容；首跑（无版本文件）仍不备份。
- 日志保持现有格式，版本号与文件名一致。

## Left to the Builder

- 卡片说明文案的具体措辞（保持「备份或迁移」的意思即可）。
- 新卡片是否需要图标副标题（当前只放 `download` 图标的按钮）。

## Testing

- `internal/bootstrap`：临时目录写一个假 db 与旧版本文件，调用 `backupDBIfNeeded`，断言生成的文件名匹配 `tagfile.db.bak.<旧>-<CoreVersion>.*`、内容与源文件一致、`core_version` 更新为 `CoreVersion`。
- `cmd/webui`：渲染首页，断言 `#home-backup` 内存在 `a[href="/api/export"]` 且导航项 `data-target="home-backup"` 存在；渲染配置页，断言不存在 `/api/export` 链接与「数据导出」导航目标。
- `go test ./... -count=1`、`make fe-check`、`make fe-test`。
