package ai

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/XingfenD/tag_file/internal/constant"
)

type RawTag struct {
	Category string `json:"category"`
	Tag      string `json:"tag"`
	Value    string `json:"value"`
}

// Matches vlm.Snippet so logged errors do not paste a runaway model answer.
const parseOutputLimit = 500

func clampRunes(text string, budget int) string {
	runes := []rune(text)
	if len(runes) <= budget {
		return text
	}
	return string(runes[:budget])
}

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
		tagName := clampRunes(strings.TrimSpace(item.Tag), constant.NameMaxRunes)
		if tagName == "" {
			continue
		}
		item.Tag = tagName
		item.Category = clampRunes(strings.TrimSpace(item.Category), constant.NameMaxRunes)
		item.Value = clampRunes(strings.TrimSpace(item.Value), constant.ValueMaxRunes)
		items = append(items, item)
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("模型没有给出任何有效标签建议: %s", outputSnippet(output))
	}
	return items, nil
}

// Drops fence-only lines; a fence line containing braces may wrap the JSON and stays.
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

func outputSnippet(output string) string {
	text := strings.TrimSpace(output)
	runes := []rune(text)
	if len(runes) <= parseOutputLimit {
		return text
	}
	return string(runes[:parseOutputLimit]) + "…"
}

// Maps category name to tag name to ids; duplicate names stay ambiguous.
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
