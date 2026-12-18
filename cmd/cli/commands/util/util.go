package util

import (
	"errors"
	"fmt"
	"os"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/serr"
	svctag "github.com/XingfenD/tag_file/internal/service/tag"
	"github.com/spf13/cobra"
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

// HintRetryByID prints a command-specific rerun hint when a tag name resolved
// ambiguously; other errors pass through untouched.
func HintRetryByID(err error, hint string) {
	var amb *svctag.AmbiguousTagError
	if errors.As(err, &amb) {
		fmt.Fprintln(os.Stderr, hint)
	}
}

// TagID resolves the tag a command acts on. The positional argument is always a
// name and an id only comes from the explicit --tag-id flag, so a tag literally
// named "1" is never shadowed by id 1.
func TagID(a *app.App, cmd *cobra.Command, name string) (uint, error) {
	if cmd.Flags().Changed("tag-id") {
		id, _ := cmd.Flags().GetUint("tag-id")
		if _, err := a.Tag.FindByID(id); err != nil {
			return 0, err
		}
		return id, nil
	}
	if name == "" {
		return 0, fmt.Errorf("需要标签名，或用 --tag-id 指定")
	}
	id, err := a.Tag.ResolveTagIDByName(name)
	if err != nil {
		HintRetryByID(err, "请重试并改用 --tag-id 指定上表中的 ID")
		return 0, err
	}
	return id, nil
}

// CategoryID resolves the category a command acts on; the positional argument is
// a name and an id only comes from the given flag.
func CategoryID(a *app.App, cmd *cobra.Command, flag, name string) (uint, error) {
	if cmd.Flags().Changed(flag) {
		id, _ := cmd.Flags().GetUint(flag)
		category, err := a.Category.FindByID(id)
		if err != nil {
			return 0, err
		}
		return category.CategoryID, nil
	}
	if name == "" {
		return 0, fmt.Errorf("需要分类项名，或用 --%s 指定", flag)
	}
	category, err := a.Category.FindByName(name)
	if err != nil {
		return 0, err
	}
	if category == nil {
		return 0, serr.NotFoundf("分类项 '%s' 不存在", name)
	}
	return category.CategoryID, nil
}

// Truncate keeps the tail of s within maxLen runes, prefixing an ellipsis when
// text is dropped; multi-byte runes stay intact, and maxLen <= 3 returns the
// leading runes without an ellipsis.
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
