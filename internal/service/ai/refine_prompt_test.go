package ai

import (
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
)

// 提示词测试随 refine 阶段与 vision 阶段一并校验。与 parse_test.go 同包 (ai) 而不是 ai_test:
// TestVisionFreePrompt 需要直接引用未导出常量 visionFreePrompt。

// seedRefineLibrary 建一份小标签库: 两个分类、一条两级路径带预设值、一个孤立根标签。
// 沿用 parse_test.go 里 prompt 测试的 seed 手法 (setupTagLibraryDB + AddCategory +
// AddTag + AddTagValue), 让提取前后的 BuildPrompt 输出与整理提示词都落在同一份数据上。
func seedRefineLibrary(t *testing.T) {
	t.Helper()
	catSvc := newPromptCategorySvc()
	tagService := newPromptTagSvc()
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

// TestBuildPromptExcludesRefineWording 守 vision 侧不该出现的整理措辞:
// 两段提示词共用一个 Service, 但帧标签和整理要求只属于 refine 阶段。
func TestBuildPromptExcludesRefineWording(t *testing.T) {
	setupTagLibraryDB(t)
	seedRefineLibrary(t)

	prompt, err := newPromptSvc().BuildPrompt()
	if err != nil {
		t.Fatalf("BuildPrompt: %v", err)
	}
	for _, forbidden := range []string{"帧:", "整理"} {
		if strings.Contains(prompt, forbidden) {
			t.Errorf("BuildPrompt 混入了整理字样 %q:\n----\n%s", forbidden, prompt)
		}
	}
}

// TestFormatRefinePrompt 钉住整理提示词的语义: 标签库照常在场、逐帧原文带
// 「第 %d 帧:」标签且 FrameIndex 用原值、契约原样引用, 以及归一/合并/不凭空添加。
func TestFormatRefinePrompt(t *testing.T) {
	setupTagLibraryDB(t)
	seedRefineLibrary(t)

	frames := []model.AIFrameOutput{
		{FrameIndex: 2, RawText: "我看到一片沙滩, 好像有人在游泳。"},
		{FrameIndex: 5, RawText: "日落时分的海滩, 远处有一艘船。"},
	}

	library, err := newPromptSvc().renderPromptLibrary()
	if err != nil {
		t.Fatalf("renderPromptLibrary: %v", err)
	}
	prompt := formatRefinePrompt(library, frames)
	t.Logf("refine prompt:\n----\n%s----", prompt)

	for _, want := range []string{
		// 库段落: 分类名、标签路径、预设值。
		"场景内容", "主体", "户外 / 海滩", "预设值",
		// 逐帧原文: 帧标签用 FrameIndex 原值, 原文原样附上。
		"第 2 帧:", "第 5 帧:",
		"我看到一片沙滩, 好像有人在游泳。",
		"日落时分的海滩, 远处有一艘船。",
		// 固定契约。
		wantContract,
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("整理提示词缺少 %q:\n----\n%s", want, prompt)
		}
	}

	// 帧标签顺序即传入顺序, 且必须出现在库段落之后、整理要求之前。
	libraryStart := strings.Index(prompt, promptTree)
	frame2 := strings.Index(prompt, "第 2 帧:")
	frame5 := strings.Index(prompt, "第 5 帧:")
	rules := strings.Index(prompt, promptRefineRules)
	if !(libraryStart >= 0 && libraryStart < frame2 && frame2 < frame5 && frame5 < rules) {
		t.Errorf("提示词小节顺序不对 (库=%d, 第2帧=%d, 第5帧=%d, 整理要求=%d):\n----\n%s",
			libraryStart, frame2, frame5, rules, prompt)
	}
}

// TestVisionFreePrompt: 自由描述提示词不给格式, 所以契约和 JSON 字样一个字都不许出现。
func TestVisionFreePrompt(t *testing.T) {
	if strings.TrimSpace(visionFreePrompt) == "" {
		t.Fatal("visionFreePrompt 为空")
	}
	if strings.Contains(visionFreePrompt, promptContract) || strings.Contains(visionFreePrompt, wantContract) {
		t.Errorf("visionFreePrompt 不该带输出契约:\n%s", visionFreePrompt)
	}
	if strings.Contains(visionFreePrompt, "JSON") {
		t.Errorf("visionFreePrompt 不该出现 JSON 字样:\n%s", visionFreePrompt)
	}
}
