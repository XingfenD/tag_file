// Package validate trims names and values and enforces model column rune budgets.
package validate

import (
	"strings"
	"unicode/utf8"

	"github.com/XingfenD/tag_file/internal/constant"
	"github.com/XingfenD/tag_file/internal/service/serr"
)

func Name(raw, field string, required bool) (string, error) {
	return text(raw, field, required, constant.NameMaxRunes)
}

func Value(raw, field string, required bool) (string, error) {
	return text(raw, field, required, constant.ValueMaxRunes)
}

func text(raw, field string, required bool, maxRunes int) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if required && trimmed == "" {
		return "", serr.Invalidf("%s不能为空", field)
	}
	if utf8.RuneCountInString(trimmed) > maxRunes {
		return "", serr.Invalidf("%s不能超过 %d 个字符", field, maxRunes)
	}
	return trimmed, nil
}
