# 首页数据备份 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把「数据导出」卡片从系统配置页搬到首页，并让版本变更时的自动备份在文件名里带上新旧版本号。

**Architecture:** 首页新增一个 `data-section` 卡片并从 `sectionNav` 直达；配置页删掉导出卡片与导航项；`backupDBIfNeeded` 的文件名改为 `tagfile.db.bak.<旧>-<新>.<时间戳>`，版本文件读取统一 `TrimSpace`。

**Tech Stack:** Go 1.25、html/template + Alpine.js、原生 CSS、Go `net/html` DOM 断言。

**Spec:** `docs/superpowers/specs/2026-12-01-home-data-backup-design.md`

## Global Constraints

- 测试只断言渲染后的 DOM 与真实文件行为，不对 `.html`、`.js`、`.css` 源文本做子串扫描。
- 版本号按 `AGENTS.md` 同提交更新：core `0.17.7`（`docs/CHANGELOG.md`）、webui `6.4.10`（`docs/CHANGELOG_webui.md`）。
- 不新增数据库导入/恢复接口，不改 `GET /api/export` 行为。
- 注释只陈述当前不变量，不写历史。
- 关卡：`go test ./... -count=1`、`make fe-check`、`make fe-test`。

## Review Focus

1. 版本文件带尾随换行或空格：必须按 trim 后的内容比较与命名，否则每次启动都会重复备份（Task 1 测试用 `"0.0.1\n"` 覆盖）。
2. 首次运行没有版本文件：不生成备份，只写入当前版本（Task 1 测试断言目录里没有 `*.bak.*`）。
3. 版本未变化：重复启动不产生新备份（Task 1 测试断言备份数量不增加）。
4. 导出入口迁移后残留：配置页不得再有 `/api/export` 链接或 `config-card-export` 导航目标（Task 2 DOM 测试）。
5. 导出按钮在禁用 JS 的浏览器里仍可用：必须是普通 `<a href="/api/export">`（Task 2 测试断言锚点与 href）。

---

### Task 1: 备份文件名带版本号

**Files:**
- Modify: `internal/bootstrap/init.go:20-58`（`backupDBIfNeeded`）
- Create: `internal/bootstrap/init_test.go`
- Modify: `internal/constant/version.go`（`CoreVersion` → `0.17.7`）
- Modify: `docs/CHANGELOG.md`（顶部新增 0.17.7 条目）

**Interfaces:**
- Consumes: `constant.CoreVersion`、`filepath.Dir(dbPath)` 下的 `core_version` 文件。
- Produces: 备份文件名格式 `"<dbPath>.bak.<trim(prev)>-<CoreVersion>.<20060102_150405>"`。

- [ ] **Step 1: 写失败测试**

新建 `internal/bootstrap/init_test.go`（`package bootstrap`），三个用例：

```go
func TestBackupFileNameCarriesBothVersions(t *testing.T)
// dir=TempDir；写 dbPath 内容 "db-bytes"；写 core_version 内容 "0.0.1\n"；
// backupDBIfNeeded(dbPath) 后：
//   filepath.Glob(dir + "/tagfile.db.bak.0.0.1-" + constant.CoreVersion + ".*") 恰好 1 个
//   备份内容 == "db-bytes"
//   core_version trim 后 == constant.CoreVersion

func TestBackupSkippedOnFirstRun(t *testing.T)
// 只有 dbPath，没有 core_version；调用后 Glob(dir+"/*.bak.*") 为空，core_version == CoreVersion

func TestBackupSkippedWhenVersionUnchanged(t *testing.T)
// core_version 已是 constant.CoreVersion；调用两次后 Glob(dir+"/*.bak.*") 仍为空
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/bootstrap/ -run TestBackup -count=1`
Expected: FAIL —— 现有文件名为 `tagfile.db.bak.<ts>`，glob 匹配不到。

- [ ] **Step 3: 改实现**

`backupDBIfNeeded` 中版本读取后统一 `strings.TrimSpace(string(prevVersion))`，比较用 trim 后的值；文件名用：

```go
ts := time.Now().Format("20060102_150405")
backupPath := fmt.Sprintf("%s.bak.%s-%s.%s", dbPath, prevVersion, constant.CoreVersion, ts)
```

日志里的版本输出改用同一个 trim 后的值；首跑与同版本分支保持现有行为。

- [ ] **Step 4: 运行确认通过**

Run: `go test ./internal/bootstrap/ -run TestBackup -count=1`
Expected: PASS。

- [ ] **Step 5: 版本与日志**

`CoreVersion` 改为 `"0.17.7"`；`docs/CHANGELOG.md` 顶部加：

```
## [0.17.7] - 2026-12-01

### Changed / 变更

- Version-change backups embed the previous and current core version in the file name.
- 版本变更时的数据库备份在文件名里带上新旧 core 版本号。
```

- [ ] **Step 6: 关卡与提交**

Run: `go test ./internal/bootstrap/ ./internal/... -count=1`
Expected: PASS。

```bash
git add internal/bootstrap/init.go internal/bootstrap/init_test.go internal/constant/version.go docs/CHANGELOG.md
git commit -m "feat(core): name version backup files after both versions"
```

---

### Task 2: 数据导出迁到首页

**Files:**
- Modify: `cmd/webui/templates/home.html`（新卡片 + `sectionNav` 项）
- Modify: `cmd/webui/templates/config.html`（删卡片与导航项）
- Modify: `cmd/webui/static/css/components/config.css:216`（清掉 `#config-card-export` 选择器）
- Create: `cmd/webui/home_backup_test.go`
- Modify: `cmd/webui/constant/version.go`（`WebuiVersion` → `6.4.10`）
- Modify: `docs/CHANGELOG_webui.md`（顶部新增 6.4.10 条目）

**Interfaces:**
- Consumes（现有测试助手，`package main`）：`renderPageContent(t, page)`、`parseHTML(t, page, out)`、`findElementByID(root, id)`、`hasClass(n, class)`。
- Produces：首页渲染出 `div#home-backup[data-section]`，其内含 `a[href="/api/export"]`；`sectionNav` 含 `data-target="home-backup"`。

- [ ] **Step 1: 写失败测试**

新建 `cmd/webui/home_backup_test.go`：

```go
func TestHomeHostsDatabaseExport(t *testing.T)
// out := renderPageContent(t, "home"); doc := parseHTML(t, "home", out)
// section := findElementByID(doc, "home-backup") 不能为 nil
// section 内存在 a 元素且 href == "/api/export"
// 文档内存在 a.section-nav-item 且 data-target == "home-backup"

func TestConfigNoLongerHostsDatabaseExport(t *testing.T)
// out := renderPageContent(t, "config"); doc := parseHTML(t, "config", out)
// 不存在 href == "/api/export" 的 a
// 不存在 data-target == "config-card-export" 的 a
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./cmd/webui/ -run 'TestHomeHostsDatabaseExport|TestConfigNoLongerHostsDatabaseExport' -count=1`
Expected: 第一个 FAIL（首页没有 `#home-backup`），第二个 FAIL（配置页仍有导出链接）。

- [ ] **Step 3: 改首页**

`home.html` 的 `sectionNav` Items 在「常用工作流」之后加 `(dict "ID" "home-backup" "Label" "数据备份")`；`split-main` 内「常用工作流」卡片之后加：

```html
<div class="card" id="home-backup" data-section>
    <h3 class="card-title">数据备份</h3>
    <p class="text-muted mt-sm mb-md">将数据库导出为 SQL 文件，可用于备份或迁移。</p>
    <a href="/api/export" class="btn btn-default">{{template "icon" (dict "Name" "download")}} 导出 SQL 文件</a>
</div>
```

- [ ] **Step 4: 改配置页**

删除 `config.html` 里 `#config-card-export` 整块与 `.config-nav` 里的「数据导出」条目；`config.css` 中 `.config-group, #config-card-export { scroll-margin-top: ... }` 去掉 `#config-card-export`。

- [ ] **Step 5: 运行测试**

Run: `go test ./cmd/webui/ -run 'TestHomeHostsDatabaseExport|TestConfigNoLongerHostsDatabaseExport' -count=1`
Expected: PASS。

- [ ] **Step 6: 版本与日志**

`WebuiVersion` 改为 `"6.4.10"`；`docs/CHANGELOG_webui.md` 顶部加：

```
## [6.4.10] - 2026-12-01

### Changed / 变更

- The database export card moves from the system config page to the home console, next to the workflow shortcuts.
- 数据导出卡片从系统配置页移到首页，和常用工作流放在一起。
```

- [ ] **Step 7: 全量关卡与提交**

Run: `go test ./... -count=1 && make fe-check && make fe-test`
Expected: 全部通过。

```bash
git add cmd/webui/templates/home.html cmd/webui/templates/config.html cmd/webui/static/css/components/config.css cmd/webui/home_backup_test.go cmd/webui/constant/version.go docs/CHANGELOG_webui.md
git commit -m "feat(webui): host the database export on the home console"
```
