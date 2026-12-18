package ai

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// RawTag is one suggestion as the model wrote it: trimmed and cut to column width,
// not checked against the tag library, not resolved to ids, and not stored.
type RawTag struct {
	Category string `json:"category"`
	Tag      string `json:"tag"`
	Value    string `json:"value"`
}

// parseOutputLimit is how much of the model's text an error keeps, mirroring
// vlm.Snippet on the transport side: enough to see what went wrong without
// pasting a runaway answer into the task log.
const parseOutputLimit = 500

// 列预算（internal/model/ai.go：raw 与 Final* 副本共用）：SQLite 不校验声明长度，
// 模型答案不在这里夹紧就无处夹紧，几 KB 的“标签名”会进审核队列并被当作真标签名通过。
// 按 rune 计：中文标签名是常态，按字节切会截出乱码。
const (
	nameBudget  = 100
	valueBudget = 200
)

func clampRunes(text string, budget int) string {
	runes := []rune(text)
	if len(runes) <= budget {
		return text
	}
	return string(runes[:budget])
}

// ParseSuggestions 容忍模型输出的常见毛病（围栏、外层散文、["category":…] 式方括号），
// 全部救不回来才报错：悄悄产出零建议与“真没找到”在界面上无法区分。
func ParseSuggestions(output string) ([]RawTag, error) {
	text := stripFences(output)
	start, end := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if start < 0 || end < start {
		return nil, fmt.Errorf("模型输出里没有 JSON 对象: %s", outputSnippet(output))
	}

	slice := text[start : end+1]
	var payload struct {
		Tags []RawTag `json:"tags"`
	}
	err := json.Unmarshal([]byte(slice), &payload)
	if err != nil {
		var syntax *json.SyntaxError
		if errors.As(err, &syntax) {
			if fixed, changed := repairElementBrackets(slice); changed {
				err = json.Unmarshal([]byte(fixed), &payload)
			}
		}
	}
	if err != nil {
		return nil, fmt.Errorf("解析模型输出失败: %v, 原文: %s", err, outputSnippet(output))
	}

	items := make([]RawTag, 0, len(payload.Tags))
	for _, item := range payload.Tags {
		// Trim first and clamp second: the budget is spent on what a reviewer sees,
		// and a name that only whitespace fills is still dropped rather than kept as a
		// clamped blank.
		tagName := clampRunes(strings.TrimSpace(item.Tag), nameBudget)
		if tagName == "" {
			// 没有标签名的条目入不了库, 也不该占审核队列的位置。
			continue
		}
		item.Tag = tagName
		item.Category = clampRunes(strings.TrimSpace(item.Category), nameBudget)
		item.Value = clampRunes(strings.TrimSpace(item.Value), valueBudget)
		items = append(items, item)
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("模型没有给出任何有效标签建议: %s", outputSnippet(output))
	}
	return items, nil
}

// stripFences 只删不含花括号的围栏行：小模型会把整段答案内联（```json {"tags":…}），
// 删这种带括号的行等于扔掉 JSON，后续花括号切片救不回来。
func stripFences(text string) string {
	lines := strings.Split(text, "\n")
	kept := lines[:0]
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") && !strings.ContainsAny(trimmed, "{}") {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

// Element-level bracket repairs for malformed flat tags arrays (e.g. }],[ or [[).
var (
	bracketAfterObject = regexp.MustCompile(`\}\s*\]\s*,\s*\[`)
	bracketMiddle      = regexp.MustCompile(`\]\s*,\s*\[`)
	bracketFirst       = regexp.MustCompile(`\[\s*\[`)
	bracketLast        = regexp.MustCompile(`\]\s*\]\s*\}`)
)

func repairElementBrackets(slice string) (string, bool) {
	fixed := bracketAfterObject.ReplaceAllString(slice, "},{")
	fixed = bracketMiddle.ReplaceAllString(fixed, "},{")
	fixed = bracketFirst.ReplaceAllString(fixed, "[{")
	fixed = bracketLast.ReplaceAllString(fixed, "}]}")
	return fixed, fixed != slice
}

// outputSnippet truncates model output on a rune boundary for error messages.
func outputSnippet(output string) string {
	text := strings.TrimSpace(output)
	runes := []rune(text)
	if len(runes) <= parseOutputLimit {
		return text
	}
	return string(runes[:parseOutputLimit]) + "…"
}

// tagLibrary indexes the library by category name and tag name, read once per
// recognition task. Matching is exact because the prompt demands the library's
// spelling; a name that repeats under several parents of one category stays
// ambiguous and never resolves to an id.
type tagLibrary map[string]map[string][]uint

func (s *Service) loadTagLibrary() (tagLibrary, error) {
	tags, _, err := s.tagSvc.ListTagsByCategoryID(0, 0, 0)
	if err != nil {
		return nil, fmt.Errorf("读取标签库失败: %w", err)
	}
	library := make(tagLibrary, len(tags))
	for _, tag := range tags {
		category := tag.Category.CategoryName
		if library[category] == nil {
			library[category] = make(map[string][]uint)
		}
		library[category][tag.TagName] = append(library[category][tag.TagName], tag.TagID)
	}
	return library, nil
}

// matchTag looks one suggestion up in the preloaded library. An empty category
// or tag is no match, a missing entry returns nil, and a name that repeats
// under several parents returns nil as well: no id can be claimed for it.
func matchTag(library tagLibrary, categoryName, tagName string) *uint {
	if categoryName == "" || tagName == "" {
		return nil
	}
	ids := library[categoryName][tagName]
	if len(ids) != 1 {
		return nil
	}
	id := ids[0]
	return &id
}
