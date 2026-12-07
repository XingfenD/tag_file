package util

import (
	"fmt"

	"github.com/XingfenD/tag_file/internal/model"
)

func FormatSize(size int64) string {
	const unit = 1024
	if size < unit {
		return fmt.Sprintf("%d B", size)
	}
	div, exp := int64(unit), 0
	for n := size / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(size)/float64(div), "KMGTPE"[exp])
}

func PrintTagLines(tags []model.Tag, valMap map[uint][]string) {
	for _, t := range tags {
		vals := valMap[t.TagID]
		if len(vals) == 0 {
			fmt.Printf("  [%s] %s\n", t.Category.CategoryName, t.TagName)
			continue
		}
		for _, v := range vals {
			fmt.Printf("  [%s] %s:%s\n", t.Category.CategoryName, t.TagName, v)
		}
	}
}

// Truncate keeps the tail of s within maxLen characters, prefixing an ellipsis
// when text is dropped. It slices runes so a multi-byte character is never cut
// in half, and a budget of at most 3 returns the leading runes instead of an
// ellipsis that would not fit.
func Truncate(s string, maxLen int) string {
	if maxLen <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return string(runes[:maxLen])
	}
	return "..." + string(runes[len(runes)-maxLen+3:])
}
