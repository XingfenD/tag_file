package ai

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	repoCategory "github.com/XingfenD/tag_file/internal/repository/category"
	repoConfig "github.com/XingfenD/tag_file/internal/repository/config"
	repoFile "github.com/XingfenD/tag_file/internal/repository/file"
	repoTag "github.com/XingfenD/tag_file/internal/repository/tag"
	repoTagGroup "github.com/XingfenD/tag_file/internal/repository/taggroup"
	categorySvc "github.com/XingfenD/tag_file/internal/service/category"
	configSvc "github.com/XingfenD/tag_file/internal/service/config"
	fileSvc "github.com/XingfenD/tag_file/internal/service/file"
	tagSvc "github.com/XingfenD/tag_file/internal/service/tag"
	"github.com/XingfenD/tag_file/internal/testdb"
	"github.com/XingfenD/tag_file/pkg/configschema"
)

// RefineEnabled 是阶段二的总开关：off 必须为 false（默认态即单段行为），
// 其余枚举值都是某个端点。
func TestRefineEnabled(t *testing.T) {
	if RefineEnabled(Settings{RefineProvider: RefineOff}) {
		t.Error("off 不应启用整理（默认状态必须保持单段行为）")
	}
	for _, p := range []string{ProviderOllama, ProviderOpenAI, ProviderAnthropic} {
		if !RefineEnabled(Settings{RefineProvider: p}) {
			t.Errorf("RefineProvider = %q, want refine enabled", p)
		}
	}
}

// checkRefineModel 镜像 checkProviderModel：off 无模型可要求；已选端点的
// 模型名为空是配置错误，绝不静默回落单段。
func TestCheckRefineModel(t *testing.T) {
	if err := checkRefineModel(Settings{RefineProvider: RefineOff}); err != nil {
		t.Errorf("off = %v, want nil", err)
	}

	if err := checkRefineModel(Settings{RefineProvider: ProviderOpenAI}); err == nil {
		t.Fatal("openai 空模型必须报配置错误")
	}
	if err := checkRefineModel(Settings{RefineProvider: ProviderOpenAI, RefineOpenAIModel: "qwen3-max"}); err != nil {
		t.Errorf("openai 已填模型 = %v, want nil", err)
	}

	// 各端点只看自己的模型字段。
	if err := checkRefineModel(Settings{RefineProvider: ProviderOllama, RefineOpenAIModel: "x"}); err == nil {
		t.Error("ollama 空整理模型应报错, 哪怕 openai 模型已填")
	}
	if err := checkRefineModel(Settings{RefineProvider: ProviderOllama, RefineOllamaModel: "qwen2.5vl:7b"}); err != nil {
		t.Errorf("ollama 已填模型 = %v, want nil", err)
	}
	if err := checkRefineModel(Settings{RefineProvider: ProviderAnthropic, RefineAnthropicModel: "claude-sonnet-4"}); err != nil {
		t.Errorf("anthropic 已填模型 = %v, want nil", err)
	}
}

// dir 是未导出字段: 外部包(ai_test)构造不出带临时目录的 ExtractedFrames,
// 所以 Cleanup 的 nil 安全与幂等只能在包内测试。真实 extractor 在成功时把
// 目录移交给调用方, 测试 fake 只填 Paths, 这个方法是唯一的清理入口。

func TestExtractedFramesCleanup(t *testing.T) {
	var nilFrames *ExtractedFrames
	nilFrames.Cleanup() // nil 接收者不得 panic

	scratch := filepath.Join(t.TempDir(), "tagfile-ai-test")
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		t.Fatal(err)
	}
	f := &ExtractedFrames{dir: scratch}
	f.Cleanup()
	f.Cleanup() // 幂等: 第二次调用无害
	if _, err := os.Stat(scratch); !os.IsNotExist(err) {
		t.Fatalf("Cleanup 没有删掉 %s", scratch)
	}
}

// loadFrames reads the media under the workspace the file service was given,
// not under the process working directory.
func TestLoadFramesResolvesAgainstTheWorkspace(t *testing.T) {
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, "pics"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(ws, "pics", "a.jpg"), []byte("image-bytes"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	t.Chdir(t.TempDir())

	db := testdb.New(t)
	fs, err := fileSvc.NewService(
		repoFile.NewRepository(db),
		tagSvc.NewService(repoTag.NewRepository(db), categorySvc.NewService(repoCategory.NewRepository(db))),
		configSvc.NewService(repoConfig.NewRepository(db), configschema.NewRegistry(ConfigBlock())),
		repoTagGroup.NewRepository(db),
		ws,
		filepath.Join(ws, ".tagfile"),
	)
	if err != nil {
		t.Fatalf("new file service: %v", err)
	}
	s := &Service{fileSvc: fs}

	frames, err := s.loadFrames(context.Background(), &model.File{FilePath: "pics/a.jpg"}, Settings{})
	if err != nil {
		t.Fatalf("loadFrames: %v", err)
	}
	if len(frames) != 1 || string(frames[0]) != "image-bytes" {
		t.Fatalf("frames = %d bytes, want the workspace image", len(frames))
	}
}

func TestMergeRawTags(t *testing.T) {
	cases := []struct {
		name string
		in   []RawTag
		want []RawTag
	}{
		{"空输入", nil, []RawTag{}},
		{"跨帧精确重复折叠", []RawTag{{"主体", "猫", "橘色"}, {"主体", "猫", "橘色"}}, []RawTag{{"主体", "猫", "橘色"}}},
		{"同标签不同值都保留", []RawTag{{"颜色", "裤子", "黑色"}, {"颜色", "裤子", "白色"}}, []RawTag{{"颜色", "裤子", "黑色"}, {"颜色", "裤子", "白色"}}},
		{"空值让位带值_空在前", []RawTag{{"主体", "猫", ""}, {"主体", "猫", "橘色"}}, []RawTag{{"主体", "猫", "橘色"}}},
		{"空值让位带值_空在后", []RawTag{{"主体", "猫", "橘色"}, {"主体", "猫", ""}}, []RawTag{{"主体", "猫", "橘色"}}},
		{"无带值兄弟时空值保留", []RawTag{{"主体", "猫", ""}}, []RawTag{{"主体", "猫", ""}}},
		{"保序_首次出现", []RawTag{{"主体", "猫", "橘色"}, {"材质", "皮革", ""}, {"主体", "猫", "橘色"}}, []RawTag{{"主体", "猫", "橘色"}, {"材质", "皮革", ""}}},
	}
	for _, c := range cases {
		got := mergeRawTags(c.in)
		if len(got) != len(c.want) {
			t.Fatalf("%s: got %v, want %v", c.name, got, c.want)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Fatalf("%s: got %v, want %v", c.name, got, c.want)
			}
		}
	}
}

// 提示词测试随 refine 阶段与 vision 阶段一并校验。与 parse_test.go 同包 (ai) 而不是 ai_test:
// TestVisionFreePrompt 需要直接引用未导出常量 visionFreePrompt。

// seedRefineLibrary 建一份小标签库: 两个分类、一条两级路径带预设值、一个孤立根标签。
// 沿用 parse_test.go 里 prompt 测试的 seed 手法 (setupTagLibraryDB + AddCategory +
// AddTag + AddTagValue), 让提取前后的 BuildPrompt 输出与整理提示词都落在同一份数据上。
func seedRefineLibrary(t *testing.T) {
	t.Helper()
	catSvc := newPromptCategorySvc(t)
	tagService := newPromptTagSvc(t)
	if _, err := catSvc.AddCategory("场景内容", ""); err != nil {
		t.Fatalf("add category 场景内容: %v", err)
	}
	if _, err := catSvc.AddCategory("主体", ""); err != nil {
		t.Fatalf("add category 主体: %v", err)
	}
	for _, s := range []struct{ category, name, parent string }{
		{"场景内容", "户外", ""},
		{"场景内容", "海滩", "户外"},
		{"主体", "人像", ""},
	} {
		if _, err := tagService.AddTag(s.category, s.name, "", s.parent); err != nil {
			t.Fatalf("add tag %s/%s (parent %q): %v", s.category, s.name, s.parent, err)
		}
	}
	if _, err := tagService.AddTagValue("海滩", "日落"); err != nil {
		t.Fatalf("add tag value: %v", err)
	}
}

// TestBuildPromptExcludesRefineWording 守 vision 侧不该出现的整理段落:
// 两段提示词共用一个 Service, 但整理阶段的固定段落只属于 refine 阶段。
func TestBuildPromptExcludesRefineWording(t *testing.T) {
	setupTagLibraryDB(t)
	seedRefineLibrary(t)

	prompt, err := newPromptSvc(t).BuildPrompt()
	if err != nil {
		t.Fatalf("BuildPrompt: %v", err)
	}
	for _, forbidden := range []string{promptRefineHead, promptRefineFrames, promptRefineRules} {
		if strings.Contains(prompt, forbidden) {
			t.Errorf("BuildPrompt 混入了整理阶段段落 %q:\n----\n%s", forbidden, prompt)
		}
	}
}

// TestFormatRefinePrompt 钉住整理提示词的输入面: 标签库照常在场、两帧原文逐字各带一份、
// 契约原样引用。逐帧标号与段落顺序不是契约。
func TestFormatRefinePrompt(t *testing.T) {
	setupTagLibraryDB(t)
	seedRefineLibrary(t)

	frames := []model.AIFrameOutput{
		{FrameIndex: 2, RawText: "我看到一片沙滩, 好像有人在游泳。"},
		{FrameIndex: 5, RawText: "日落时分的海滩, 远处有一艘船。"},
	}

	library, err := newPromptSvc(t).renderPromptLibrary()
	if err != nil {
		t.Fatalf("renderPromptLibrary: %v", err)
	}
	prompt := formatRefinePrompt(library, frames)
	t.Logf("refine prompt:\n----\n%s----", prompt)

	for _, want := range []string{
		// 库段落: 分类名、标签名、预设值。
		"场景内容", "主体", "海滩", "日落",
		// 固定契约。
		wantContract,
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("整理提示词缺少 %q:\n----\n%s", want, prompt)
		}
	}
	for _, frame := range frames {
		if got := strings.Count(prompt, frame.RawText); got != 1 {
			t.Errorf("帧 %d 的原文在提示词里出现 %d 次, want 1", frame.FrameIndex, got)
		}
	}
}

// TestVisionFreePrompt: 自由描述提示词不给格式, 所以契约一个字都不许出现。
func TestVisionFreePrompt(t *testing.T) {
	if strings.TrimSpace(visionFreePrompt) == "" {
		t.Fatal("visionFreePrompt 为空")
	}
	if strings.Contains(visionFreePrompt, promptContract) {
		t.Errorf("visionFreePrompt 不该带输出契约:\n%s", visionFreePrompt)
	}
}
