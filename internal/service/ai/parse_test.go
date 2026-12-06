package ai

import (
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"github.com/XingfenD/tag_file/internal/model"
	repoAI "github.com/XingfenD/tag_file/internal/repository/ai"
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
	"gorm.io/gorm"
)

// These tests run in the in-package test package because
// TestMatchTag_HitsOnlyWithinCategory calls the unexported s.matchTag; Go
// cannot reach an unexported method from ai_test.

// promptDBs maps the current test name to the database setupTagLibraryDB
// registered, so in-package helpers that only carry *testing.T resolve their
// own fixture instead of sharing one mutable package handle.
var promptDBs sync.Map

func setupTagLibraryDB(t *testing.T) {
	t.Helper()
	db := testdb.New(t)
	promptDBs.Store(t.Name(), db)
	t.Cleanup(func() { promptDBs.Delete(t.Name()) })
}

func promptDBOf(t *testing.T) *gorm.DB {
	t.Helper()
	for name := t.Name(); name != ""; {
		if v, ok := promptDBs.Load(name); ok {
			return v.(*gorm.DB)
		}
		if i := strings.LastIndex(name, "/"); i >= 0 {
			name = name[:i]
		} else {
			break
		}
	}
	t.Fatal("no fixture database for this test; call setupTagLibraryDB first")
	return nil
}

func newPromptCategorySvc(t *testing.T) *categorySvc.Service {
	return categorySvc.NewService(repoCategory.NewRepository(promptDBOf(t)))
}

func newPromptTagSvc(t *testing.T) *tagSvc.Service {
	return tagSvc.NewService(repoTag.NewRepository(promptDBOf(t)), newPromptCategorySvc(t))
}

func mustFileSvc(t *testing.T, db *gorm.DB, configS *configSvc.Service) *fileSvc.Service {
	fs, err := fileSvc.NewService(
		repoFile.NewRepository(db),
		newPromptTagSvc(t),
		configS,
		repoTagGroup.NewRepository(db),
		"",
		"",
	)
	if err != nil {
		panic(err)
	}
	return fs
}

// newPromptSvc wires a fresh Service against promptDBOf(t).
func newPromptSvc(t *testing.T) *Service {
	db := promptDBOf(t)
	configS := configSvc.NewService(repoConfig.NewRepository(db), configschema.NewRegistry(ConfigBlock()))
	return NewService(
		repoAI.NewRepository(db),
		mustFileSvc(t, db, configS),
		newPromptTagSvc(t),
		newPromptCategorySvc(t),
		configS,
	)
}

// wantContract is the fixed output contract the prompt has to hand the model.
const wantContract = `{"tags":[{"category":"<现有分类名>","tag":"<标签名>","value":"<可选,自由文本>"}]}`

func TestBuildPrompt_ContainsCategoriesTreeAndValues(t *testing.T) {
	setupTagLibraryDB(t)

	catSvc := newPromptCategorySvc(t)
	tagService := newPromptTagSvc(t)
	seed := func(category, name, parent string) {
		t.Helper()
		if _, err := tagService.AddTag(category, name, "", parent); err != nil {
			t.Fatalf("add tag %s/%s (parent %q): %v", category, name, parent, err)
		}
	}
	if _, err := catSvc.AddCategory("场景内容", ""); err != nil {
		t.Fatalf("add category: %v", err)
	}
	if _, err := catSvc.AddCategory("主体", ""); err != nil {
		t.Fatalf("add category: %v", err)
	}
	seed("场景内容", "户外", "")
	seed("场景内容", "海滩", "户外")
	seed("主体", "人像", "")
	if _, err := tagService.AddTagValue("海滩", "日落"); err != nil {
		t.Fatalf("add tag value: %v", err)
	}

	prompt, err := newPromptSvc(t).BuildPrompt()
	if err != nil {
		t.Fatalf("BuildPrompt: %v", err)
	}
	if prompt == "" {
		t.Fatal("BuildPrompt returned an empty prompt")
	}
	// 措辞是要给人看的, 断言只钉得住关键字, 所以 -v 下把整段打出来。
	t.Logf("prompt:\n----\n%s----", prompt)

	// 分类清单、完整路径、路径上那条预设值、固定契约, 少一段模型就会开始编同义词而不是
	// 复用已有名字。预设值要连着它所属的那条路径断言, 否则全 dump 在一起也能过。
	for _, want := range []string{"场景内容", "主体", "户外", "海滩", "人像", wantContract} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt 缺少 %q:\n----\n%s", want, prompt)
		}
	}
	// 预设值只以「日落」出现在海滩那一行, 所以含它的行必须同时含「海滩」。
	if line := lineContaining(t, prompt, "日落"); !strings.Contains(line, "海滩") {
		t.Errorf("预设值 日落 没跟着「海滩」那条路径渲染: %q", line)
	}
	// 模型不许被要求输出父标签、置信度、描述: 只认契约里的三个字段。
	for _, forbidden := range []string{`"description"`, `"confidence"`, `"parent"`} {
		if strings.Contains(prompt, forbidden) {
			t.Errorf("prompt 把 %q 当成输出字段要求了, 契约里只能有 category/tag/value:\n----\n%s", forbidden, prompt)
		}
	}
}

// 不同父级下的同名标签是各自独立的记录, 预设值属于 TagID:
// 提示词里每条路径要带自己的预设值, 不能被另一条随机获胜后抄过去。
func TestBuildPrompt_SameNameTagsKeepOwnPresets(t *testing.T) {
	setupTagLibraryDB(t)

	catSvc := newPromptCategorySvc(t)
	tagService := newPromptTagSvc(t)
	valueRepo := repoTag.NewRepository(promptDBOf(t))
	if _, err := catSvc.AddCategory("场景", ""); err != nil {
		t.Fatalf("add category: %v", err)
	}
	for _, pair := range []struct{ parent, preset string }{{"户外", "日落"}, {"室内", "日出"}} {
		if _, err := tagService.AddTag("场景", pair.parent, "", ""); err != nil {
			t.Fatalf("add parent %s: %v", pair.parent, err)
		}
		child, err := tagService.AddTag("场景", "沙滩", "", pair.parent)
		if err != nil {
			t.Fatalf("add child under %s: %v", pair.parent, err)
		}
		if err := valueRepo.CreateValue(&model.TagValue{TagID: child.TagID, Value: pair.preset}); err != nil {
			t.Fatalf("create value under %s: %v", pair.parent, err)
		}
	}

	prompt, err := newPromptSvc(t).BuildPrompt()
	if err != nil {
		t.Fatalf("BuildPrompt: %v", err)
	}
	outdoor := lineContaining(t, prompt, "户外", "沙滩")
	if !strings.Contains(outdoor, "日落") || strings.Contains(outdoor, "日出") {
		t.Errorf("「户外 / 沙滩」那一行没带自己的预设值: %q", outdoor)
	}
	indoor := lineContaining(t, prompt, "室内", "沙滩")
	if !strings.Contains(indoor, "日出") || strings.Contains(indoor, "日落") {
		t.Errorf("「室内 / 沙滩」那一行没带自己的预设值: %q", indoor)
	}
}

// lineContaining returns the one prompt line that mentions every needle.
// The tree renders one tag per line, so co-location is what proves a preset
// value belongs to its tag rather than to a same-named sibling elsewhere.
func lineContaining(t *testing.T, text string, needles ...string) string {
	t.Helper()
	var found []string
	for _, line := range strings.Split(text, "\n") {
		matches := true
		for _, needle := range needles {
			if !strings.Contains(line, needle) {
				matches = false
				break
			}
		}
		if matches {
			found = append(found, line)
		}
	}
	if len(found) != 1 {
		t.Fatalf("含 %q 的行有 %d 条, want 恰 1 条:\n----\n%s", strings.Join(needles, "+"), len(found), text)
	}
	return found[0]
}

func TestBuildPrompt_TruncatesTreeBeyondDepthLimit(t *testing.T) {
	setupTagLibraryDB(t)

	catSvc := newPromptCategorySvc(t)
	tagService := newPromptTagSvc(t)
	if _, err := catSvc.AddCategory("深度", ""); err != nil {
		t.Fatalf("add category: %v", err)
	}
	parent := ""
	for i := 1; i <= promptTagDepthLimit+5; i++ {
		name := fmt.Sprintf("层%d", i)
		if _, err := tagService.AddTag("深度", name, "", parent); err != nil {
			t.Fatalf("add tag %s under %q: %v", name, parent, err)
		}
		parent = name
	}

	prompt, err := newPromptSvc(t).BuildPrompt()
	if err != nil {
		t.Fatalf("BuildPrompt: %v", err)
	}
	// 「层 k」在第 k-1 层, 所以 层21 是最后一行可见路径, 更深一层不会出现在页面上。
	lastShown := fmt.Sprintf("层%d", promptTagDepthLimit+1)
	firstDropped := fmt.Sprintf("层%d", promptTagDepthLimit+2)
	if !strings.Contains(prompt, lastShown) {
		t.Errorf("prompt 缺少 %q, 标签树应渲染到第 %d 层:\n----\n%s", lastShown, promptTagDepthLimit, prompt)
	}
	if strings.Contains(prompt, firstDropped) {
		t.Errorf("prompt 渲染了 %q, 超出深度上限的层级必须截断:\n----\n%s", firstDropped, prompt)
	}
}

// 空标签库(首次使用)也要给出可用的提示词: 没有可列的东西, 契约照常出现。
func TestBuildPrompt_EmptyLibraryStillCarriesContract(t *testing.T) {
	setupTagLibraryDB(t)

	prompt, err := newPromptSvc(t).BuildPrompt()
	if err != nil {
		t.Fatalf("BuildPrompt on an empty library: %v", err)
	}
	if !strings.Contains(prompt, wantContract) {
		t.Errorf("prompt 缺少契约 %q:\n----\n%s", wantContract, prompt)
	}
}

func TestParseSuggestions_PlainFencedAndProse(t *testing.T) {
	body := `{"tags":[{"category":"场景内容","tag":"海滩","value":"日落"}]}`
	want := []RawTag{{Category: "场景内容", Tag: "海滩", Value: "日落"}}

	tests := []struct{ name, input string }{
		{"裸 JSON", body},
		{"json 围栏", "```json\n" + body + "\n```"},
		{"裸围栏", "```\n" + body + "\n```"},
		// 小模型常把整份答案连同围栏写在同一行: 围栏剥除不能把花括号里的 JSON 一起丢掉。
		{"围栏与 JSON 同行", "```json " + body + " ```"},
		{"前后带散文", "我看这张图想到的是:\n" + body + "\n以上, 希望有帮助。"},
		{"值带空白", `{"tags":[{"category":"  场景内容  ","tag":"  海滩  ","value":"  日落  "}]}`},
	}
	for _, tt := range tests {
		got, err := ParseSuggestions(tt.input)
		if err != nil {
			t.Errorf("%s: ParseSuggestions(%q) = nil, %v; want %+v", tt.name, tt.input, err, want[0])
			continue
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: ParseSuggestions = %+v, want %+v", tt.name, got, want)
		}
	}
}

// joycaption 一类模型会系统性地把 tags 数组的元素写成 ["category":…]（方括号
// 代替花括号）。语法错误才触发的元素级括号修复把这类答案救回来；类型错误不修，
// 免得借着别的失败改写合法字符串值。
func TestParseSuggestions_RepairsElementBrackets(t *testing.T) {
	tests := []struct {
		name, input string
		want        []RawTag
	}{
		{
			"首元素正常其余方括号",
			`{"tags":[{"category":"人物","tag":"人像","value":"人像照"],["category":"服装","tag":"袜子","value":"黑色"],["category":"背景","tag":"室内","value":""]]}`,
			[]RawTag{{Category: "人物", Tag: "人像", Value: "人像照"}, {Category: "服装", Tag: "袜子", Value: "黑色"}, {Category: "背景", Tag: "室内"}},
		},
		{
			"全部元素方括号",
			`{"tags":[["category":"a","tag":"b","value":"c"],["category":"d","tag":"e","value":"f"]]}`,
			[]RawTag{{Category: "a", Tag: "b", Value: "c"}, {Category: "d", Tag: "e", Value: "f"}},
		},
		{
			"括号间带空白",
			`{"tags":[{"category":"a","tag":"b","value":"c"}] , ["category":"d","tag":"e","value":"f"] ] }`,
			[]RawTag{{Category: "a", Tag: "b", Value: "c"}, {Category: "d", Tag: "e", Value: "f"}},
		},
	}
	for _, tt := range tests {
		got, err := ParseSuggestions(tt.input)
		if err != nil {
			t.Errorf("%s: ParseSuggestions = nil, %v; want %+v", tt.name, err, tt.want)
			continue
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: ParseSuggestions = %+v, want %+v", tt.name, got, tt.want)
		}
	}

	// 类型错误不走修复: value 是数字照样报错, 不会被括号改写悄悄救成别的形状。
	if _, err := ParseSuggestions(`{"tags":[{"category":"x","tag":"y","value":123}]}`); err == nil {
		t.Error("value 为数字竟然解析成功了")
	}
}

// spec 只要 category/tag/value 三个字段: 描述与置信度一律丢弃。丢弃的方式是「看不见」
// 而不是「报错」—— 模型自己加戏是常态, 加字段不该让整次识别失败, 因此没有开
// DisallowUnknownFields。这几条负向断言把该行为钉住: 将来谁改成严格解码, 这里先红。
func TestParseSuggestions_IgnoresUnknownFieldsAndMissingValue(t *testing.T) {
	want := []RawTag{{Category: "场景内容", Tag: "海滩", Value: "日落"}}
	noValue := []RawTag{{Category: "场景内容", Tag: "海滩"}}

	tests := []struct {
		name  string
		input string
		want  []RawTag
	}{
		{
			name:  "条目里多出描述与置信度",
			input: `{"tags":[{"category":"场景内容","tag":"海滩","value":"日落","description":"黄昏的海滩照片","confidence":0.9}]}`,
			want:  want,
		},
		{
			name:  "顶层多出说明字段",
			input: `{"tags":[{"category":"场景内容","tag":"海滩","value":"日落"}],"reasoning":"光线偏暖","count":1}`,
			want:  want,
		},
		{
			name:  "value 为 null",
			input: `{"tags":[{"category":"场景内容","tag":"海滩","value":null}]}`,
			want:  noValue,
		},
		{
			name:  "value 字段缺失",
			input: `{"tags":[{"category":"场景内容","tag":"海滩"}]}`,
			want:  noValue,
		},
	}
	for _, tt := range tests {
		got, err := ParseSuggestions(tt.input)
		if err != nil {
			t.Errorf("%s: ParseSuggestions(%q) = nil, %v; want %+v (多出来的字段必须被忽略, 不是致命错误)", tt.name, tt.input, err, tt.want[0])
			continue
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: ParseSuggestions = %+v, want %+v", tt.name, got, tt.want)
		}
	}
}

func TestParseSuggestions_RejectsGarbageAndEmpty(t *testing.T) {
	long := strings.Repeat("细", 600) + "TAILMARKER"

	tests := []struct {
		name     string
		input    string
		contains string
		absent   string
	}{
		// 纯散文里没有 JSON 对象, 必须失败而不是当成「本次没找到标签」。
		{name: "散文无 JSON", input: "我觉得这是海滩", contains: "我觉得这是海滩"},
		{name: "围栏里仍是散文", input: "```json\n抱歉, 我无法识别这张图\n```", contains: "抱歉, 我无法识别这张图"},
		{name: "截断的 JSON", input: `{"tags":[{"category":"场景内容","tag":"海`, contains: `"tags"`},
		{name: "tags 为空数组", input: `{"tags":[]}`},
		{name: "唯一条目的 tag 全空白", input: `{"tags":[{"category":"x","tag":"  "}]}`},
		{name: "tags 不是数组", input: `{"tags":"海滩"}`},
		// 原文片段只带到前 500 个字符, 长输出不能整段粘进任务日志。
		{name: "超长散文截断", input: long, contains: strings.Repeat("细", 500), absent: "TAILMARKER"},
	}
	for _, tt := range tests {
		got, err := ParseSuggestions(tt.input)
		if err == nil {
			t.Errorf("%s: ParseSuggestions(%q) = %+v, want an error", tt.name, tt.input, got)
			continue
		}
		if len(got) != 0 {
			t.Errorf("%s: ParseSuggestions returned %d suggestions next to an error, want 0", tt.name, len(got))
		}
		if tt.contains != "" && !strings.Contains(err.Error(), tt.contains) {
			t.Errorf("%s: error %q 缺少原文片段 %q", tt.name, err, tt.contains)
		}
		if tt.absent != "" && strings.Contains(err.Error(), tt.absent) {
			t.Errorf("%s: error %q 带了不该出现的 %q", tt.name, err, tt.absent)
		}
	}
}

// The model's strings are the only input to this pipeline that nobody sizes: the
// columns declare size:100/200 (internal/model/ai.go) and SQLite ignores that, so the
// parser is where a runaway answer meets a limit. Counted in runes — a cut made on
// bytes would end a Chinese name in half a character, which the review page then
// renders as mojibake.
func TestParseSuggestions_ClampsFieldsToColumnBudget(t *testing.T) {
	// 130 runes of a 3-byte character each: the rune budget and the byte budget
	// cannot be confused by this input.
	oversizedName := strings.Repeat("猫", 130)
	oversizedValue := strings.Repeat("值", 260)
	wantName := strings.Repeat("猫", nameBudget)
	wantValue := strings.Repeat("值", valueBudget)

	input := fmt.Sprintf(`{"tags":[{"category":%q,"tag":%q,"value":%q}]}`,
		oversizedName, oversizedName, oversizedValue)
	got, err := ParseSuggestions(input)
	if err != nil {
		t.Fatalf("ParseSuggestions: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("解析出 %d 条建议, want 1", len(got))
	}
	item := got[0]
	for _, field := range []struct {
		label, text, want string
	}{
		{"category", item.Category, wantName},
		{"tag", item.Tag, wantName},
		{"value", item.Value, wantValue},
	} {
		if field.text != field.want {
			t.Errorf("%s 未被截到列宽: 前 %d 个 rune 不符 (长度 %d rune / %d byte)",
				field.label, len([]rune(field.want)), len([]rune(field.text)), len(field.text))
		}
		if n := len([]rune(field.text)); n != len([]rune(field.want)) {
			t.Errorf("%s 截出来是 %d 个 rune, want %d", field.label, n, len([]rune(field.want)))
		}
	}
	// A byte-budgeted cut would have landed mid-character; this is the same claim
	// stated as the property that actually matters.
	if !utf8.ValidString(item.Tag) || !utf8.ValidString(item.Value) {
		t.Errorf("截断切在了字符中间: %q / %q", item.Tag, item.Value)
	}

	// Trimming still happens first, and a blank name is still dropped rather than
	// clamped into an empty stored row.
	blank, err := ParseSuggestions(`{"tags":[{"category":"x","tag":"   ","value":"y"},{"category":"x","tag":` + fmt.Sprintf("%q", oversizedName) + `}]}`)
	if err != nil {
		t.Fatalf("ParseSuggestions with a blank name: %v", err)
	}
	if len(blank) != 1 || blank[0].Tag != wantName {
		t.Errorf("解析结果 = %+v, want 只剩 1 条且标签名被截到列宽", blank)
	}
}

func TestMatchTag_HitsOnlyWithinCategory(t *testing.T) {
	setupTagLibraryDB(t)

	catSvc := newPromptCategorySvc(t)
	tagService := newPromptTagSvc(t)
	for _, name := range []string{"动物", "植物"} {
		if _, err := catSvc.AddCategory(name, ""); err != nil {
			t.Fatalf("add category %s: %v", name, err)
		}
	}
	cat, err := tagService.AddTag("动物", "猫", "", "")
	if err != nil {
		t.Fatalf("add tag 动物/猫: %v", err)
	}
	if _, err := tagService.AddTag("植物", "树", "", ""); err != nil {
		t.Fatalf("add tag 植物/树: %v", err)
	}

	library, err := newPromptSvc(t).loadTagLibrary()
	if err != nil {
		t.Fatalf("tagLibrary: %v", err)
	}

	// 分类 A 有「猫」→ 命中, 返回的 id 就是 A 里那个标签的 id。
	id := matchTag(library, "动物", "猫")
	if id == nil {
		t.Fatal(`matchTag("动物", "猫") = nil, want the tag id pointer`)
	}
	if *id != cat.TagID {
		t.Errorf("matchTag 返回 id %d, want %d", *id, cat.TagID)
	}

	// 分类 B 没有「猫」→ nil; 同分类里的「树」仍能命中, 证明匹配确实落在 B 上。
	if id = matchTag(library, "植物", "猫"); id != nil {
		t.Errorf(`matchTag("植物", "猫") = %v, want nil`, derefID(id))
	}
	if id = matchTag(library, "植物", "树"); id == nil {
		t.Errorf(`matchTag("植物", "树") = nil, want a hit`)
	}

	// 模型编出来的分类不是失败, 是审核期的人工纠正项。
	if id = matchTag(library, "不存在", "猫"); id != nil {
		t.Errorf(`matchTag("不存在", "猫") = %v, want nil`, derefID(id))
	}

	// 空分类名不能借「所有分类」的索引跨分类命中。
	if id = matchTag(library, "", "猫"); id != nil {
		t.Errorf(`matchTag("", "猫") = %v, want nil`, derefID(id))
	}
}

func derefID(id *uint) any {
	if id == nil {
		return nil
	}
	return *id
}
