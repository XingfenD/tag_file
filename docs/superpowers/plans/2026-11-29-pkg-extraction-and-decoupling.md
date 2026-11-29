# pkg 抽离与解耦 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** 把可复用的通用能力从 `internal/` 抽离到 `pkg/`，确立 pkg 不得依赖 internal 的分层规则。

## 目标 pkg/ 目录布局

```
pkg/
├── storage/       # 已有：SQLite 打开与连接管理
├── eventbus/      # Task 1：轻量信号广播总线（自 internal/eventbus 迁移）
├── configschema/  # Task 2：声明式配置描述符与规则校验引擎（自 internal/service/config/schema 迁移）
├── mediamime/     # Task 3：常见音视频扩展名 MIME 兜底表（自 internal/service/file/filetype.go 抽离）
├── imghash/       # Task 4：64 位 dHash 感知哈希、汉明距离、均匀抽稀与相似帧去重（自 internal/service/ai/diff.go 抽离）
├── videoframe/    # Task 5：FFmpeg 自适应间隔 + 场景切换视频抽帧器（自 internal/service/ai/frames.go 抽离）
└── vlm/           # Task 6：多 Provider 视觉/文本大模型客户端（自 internal/service/ai/{ollama,openai,anthropic}.go 抽离）
```

## 全局约束与验收门禁

- 分支：新建 `refactor/pkg-extraction`（提交前按 AGENTS.md 确认不在 master 上）。
- 硬性分层规则：`pkg/*` 严禁导入 `github.com/XingfenD/tag_file/internal/...`（Task 6 新增 `pkg/layering_test.go` 用 go/parser 永久守护）。
- 业务语义解耦原则：
  - `pkg/*` 不出现 tagfile、`[ai]`、refineMode、「审核队列」「标签 JSON」等业务概念或硬编码日志前缀；
  - 错误优先使用哨兵错误或结构化错误类型，面向用户的中文文案由 `internal/service/*` 包装；
  - 超时、最大 token、JSON 模式、缩放宽度、临时目录前缀等全部通过 Option / 配置结构体注入，默认值保持与现行行为一致。
- 每步门禁：`export PATH="$PATH:/usr/local/go/bin" && go build ./... && go vet ./... && go test ./... -count=1`。

## Task 1：迁移 eventbus + 删除 internal/repository/pagination.go 死代码

- 将 `internal/eventbus/bus.go`、`bus_test.go` 移至 `pkg/eventbus/`，更新 `internal/service/ai/service.go` 及测试中的导入路径。
- 删除零引用的死文件 `internal/repository/pagination.go`（`PaginatedResult[T]`、`paginate`、`totalPages` 全仓无调用）。
- 建议提交：`refactor(pkg): move eventbus to pkg/eventbus and delete dead repository pagination.go`。

## Task 2：迁移 internal/service/config/schema → pkg/configschema

- 将 `internal/service/config/schema/` 全部文件迁至 `pkg/configschema/`，消除 service/file、service/ai 对 service/config 子树的横向依赖。
- 清理注释里残留的具体业务键名示例，确保零 `internal/` 导入。
- 批量更新导入路径：`internal/service/config/`、`internal/service/ai/`、`internal/service/file/config_schema.go`、`internal/app/boot_test.go`、`cmd/webui/api/`。
- 验收：`grep -rn "internal/service/config/schema" internal/ cmd/` 返回空。
- 建议提交：`refactor(pkg): extract declarative config schema engine to pkg/configschema`。

## Task 3：抽离 pkg/mediamime（音视频 MIME 兜底表）

- 新建 `pkg/mediamime/mime.go` 与 `mime_test.go`，导出：
  - `TypeByExtension(path string) string`：按「系统/Go 内置 mime.TypeByExtension → 常见音视频兜底表 → 小写扩展名」顺序返回内容类型。
  - `MediaKind(mimeType string) string`（可选）：将 `image/*` / `video/*` / `audio/*` 归类为 `"image"` / `"video"` / `"audio"` / `""`（可顺手替换 `cmd/webui/api/file.go` 的 isMediaType）。
- `internal/service/file/filetype.go` 委托给 `mediamime.TypeByExtension`（或替换调用点后删掉 filetype.go）。
- 建议提交：`refactor(pkg): extract media MIME fallback detection to pkg/mediamime`。

## Task 4：抽离 pkg/imghash（64 位 dHash、均匀抽稀与相似帧去重）

- 从 `internal/service/ai/diff.go` 抽离纯标准库图像感知哈希与抽稀工具：

```go
func DHash(img image.Image) uint64
func Hamming(a, b uint64) int
func ThinUniform(total, limit int) []int
func FilterSimilarFiles(paths []string, threshold, maxFrames int) ([][]byte, error)
```

- 导出结构化错误 `type FrameError struct { Index int; Path, Op string; Err error }`（实现 `Error()` / `Unwrap()`），`pkg/imghash` 返回中性技术错误，`internal/service/ai` 按需包装中文错误提示。
- 迁移算法与去重单测至 `pkg/imghash/`，`internal/service/ai/diff.go` 瘦身为薄适配层。
- 建议提交：`refactor(pkg): extract perceptual dHash and frame deduplication to pkg/imghash`。

## Task 5：抽离 pkg/videoframe（FFmpeg 自适应抽帧器）

- 从 `internal/service/ai/frames.go` 抽离双阶段 FFmpeg + FFprobe 抽帧器，并彻底剥离业务硬编码：
  - `TempDirPrefix` 默认 `"videoframe-"`（由 ai 传入 `"tagfile-ai-"`）；
  - 日志通过可选 `Logf func(string, ...any)` 注入（去掉 `[ai]` 前缀）；
  - 复用 `pkg/imghash.ThinUniform` 消除同包耦合；
  - 导出哨兵错误 `ErrFFmpegNotFound`、`ErrNoFrames`、`ErrEmptyFrame`。
- 核心接口：

```go
type ExtractedFrames struct { Paths []string; dir string }
func (e *ExtractedFrames) Cleanup()

type ExtractOptions struct {
    IntervalSeconds, SceneCutThreshold float64
    MaxFrames, MaxWidth, CandidateMultiplier int
    TimeoutFloor, TimeoutCap, ProbeTimeout time.Duration
    TempDirPrefix string
    Logf func(string, ...any)
}

type Extractor interface {
    Extract(ctx context.Context, videoPath string, opts ExtractOptions) (*ExtractedFrames, error)
}
func NewFFmpegExtractor() Extractor
```

- `internal/service/ai/frames.go` 改为薄适配，保留 `ai.FrameExtractor`、`ai.ExtractedFrames` 和 `NewFFmpegExtractor()` 对现有测试的兼容。
- 建议提交：`refactor(pkg): extract FFmpeg adaptive video frame extractor to pkg/videoframe`。

## Task 6：抽离 pkg/vlm（多 Provider 视觉/文本客户端）+ pkg 分层守护测试

- 从 `internal/service/ai/{ollama,openai,anthropic}.go` 抽离通用 VLM 传输客户端，核心是消除 `refineMode bool` 业务泄漏：

```go
type JSONMode int
const (
    JSONModeOff JSONMode = iota
    JSONModeAlways   // 始终要求 JSON 输出
    JSONModeTextOnly // 仅纯文本调用发 response_format，带图片时不发
)

type Client interface {
    Complete(ctx context.Context, prompt string, images [][]byte) (string, error)
}
type Option func(*clientConfig)
// WithTimeout(180s), WithMaxTokens(4096), WithHTTPClient, WithJSONMode(JSONModeAlways), WithAnthropicVersion("2023-06-01")

func NewOllama(baseURL, model string, opts ...Option) Client
func NewOpenAI(baseURL, model, apiKey string, opts ...Option) Client
func NewAnthropic(baseURL, model, apiKey string, opts ...Option) Client
```

- 导出哨兵/结构化错误：`ErrMissingModel`、`ErrMissingBaseURL`、`ErrEmptyResponse`、`HTTPStatusError{Provider, StatusCode, Body}`；在 `internal/service/ai/provider.go` 中完成 `refineEnabled(settings)` → `JSONModeTextOnly` / `JSONModeAlways` 映射及中文错误适配。
- 迁移 HTTP 协议、超时、鉴权、JSONMode 与多图 MIME 嗅探测试至 `pkg/vlm/`。
- 新增 `pkg/layering_test.go`：用 go/parser 扫描 `pkg/` 下所有 `.go` 文件，断言零导入 `github.com/XingfenD/tag_file/internal/`。
- 收尾：更新 `docs/CHANGELOG.md` 与 `internal/constant/version.go`，跑完 `go build ./... && go vet ./... && go test ./... -count=1 && make build && make build-webui`。
- 建议提交：`refactor(pkg): extract multi-provider VLM clients to pkg/vlm and add pkg layering guard`。
