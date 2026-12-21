package util

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/category"
	"github.com/XingfenD/tag_file/internal/service/reference"
	"github.com/XingfenD/tag_file/internal/service/serr"
	"github.com/XingfenD/tag_file/internal/service/tag"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// pflag.Uint accepts octal input. Database IDs always use decimal notation.
type decimalID struct {
	value     uint
	allowZero bool
}

func (id *decimalID) Type() string   { return "uint" }
func (id *decimalID) String() string { return strconv.FormatUint(uint64(id.value), 10) }
func (id *decimalID) Set(raw string) error {
	n, err := strconv.ParseUint(raw, 10, 63)
	if err != nil || uint64(uint(n)) != n || (n == 0 && !id.allowZero) {
		return serr.Invalidf("无效的十进制 ID")
	}
	id.value = uint(n)
	return nil
}

func TagFlags(cmd *cobra.Command) {
	cmd.Flags().Var(&decimalID{}, "tag-id", "按十进制 ID 指定标签")
	cmd.Flags().String("tag-name", "", "严格按名称指定标签")
}

func CategoryFlags(cmd *cobra.Command, idFlag string) {
	cmd.Flags().Var(&decimalID{}, idFlag, "按十进制 ID 指定分类项")
	cmd.Flags().String("category-name", "", "严格按名称指定分类项")
}

func ParentFlags(cmd *cobra.Command) {
	cmd.Flags().String("parent", "", "父标签名或 ID（留空移到顶级）")
	cmd.Flags().Var(&decimalID{allowZero: true}, "parent-id", "父标签十进制 ID（0 表示顶级）")
	cmd.Flags().String("parent-name", "", "严格按名称指定父标签")
}

func selector(f *pflag.FlagSet, args []string, idFlag, nameFlag string) (reference.Selector, error) {
	id, err := f.GetUint(idFlag)
	if err != nil {
		return reference.Selector{}, err
	}
	name, err := f.GetString(nameFlag)
	if err != nil {
		return reference.Selector{}, err
	}
	ref := reference.Selector{ID: id, Name: name}
	if len(args) > 0 {
		ref.Text = args[0]
	}
	if (len(args) > 0 && ref.Text == "") || (f.Changed(nameFlag) && name == "") || ref == (reference.Selector{}) {
		return ref, serr.Invalidf("请提供名称或 ID，或使用 --%s / --%s", nameFlag, idFlag)
	}
	return ref, nil
}

func ResolveTag(a *app.App, cmd *cobra.Command, args []string) (*model.Tag, error) {
	ref, err := selector(cmd.Flags(), args, "tag-id", "tag-name")
	if err != nil {
		return nil, err
	}
	t, err := a.Tag.ResolveTag(ref, 0)
	return t, tagError(err, "tag-id")
}

func TagID(a *app.App, cmd *cobra.Command, args []string) (uint, error) {
	t, err := ResolveTag(a, cmd, args)
	if err != nil {
		return 0, err
	}
	return t.TagID, nil
}

func ParentSpecified(cmd *cobra.Command) bool {
	f := cmd.Flags()
	return f.Changed("parent") || f.Changed("parent-id") || f.Changed("parent-name")
}

func ParentID(a *app.App, cmd *cobra.Command, categoryID uint) (uint, error) {
	f := cmd.Flags()
	text, _ := f.GetString("parent")
	name, _ := f.GetString("parent-name")
	id, err := f.GetUint("parent-id")
	if err != nil {
		return 0, err
	}
	if f.Changed("parent-name") && name == "" {
		return 0, serr.Invalidf("--parent-name 不能为空")
	}
	ref := reference.Selector{Text: text, Name: name, ID: id}
	if ref == (reference.Selector{}) {
		return 0, nil
	}
	if (f.Changed("parent") && text == "") || (f.Changed("parent-id") && id == 0) {
		return 0, serr.Invalidf("根节点不能同时指定父标签")
	}
	parent, err := a.Tag.ResolveTag(ref, categoryID)
	if err != nil {
		return 0, tagError(err, "parent-id")
	}
	return parent.TagID, nil
}

type tagChoiceError struct {
	cause   error
	message string
}

func (e *tagChoiceError) Error() string { return e.message }
func (e *tagChoiceError) Unwrap() error { return e.cause }

func tagError(err error, flag string) error {
	var amb *tag.AmbiguousTagError
	if !errors.As(err, &amb) {
		return err
	}
	var options strings.Builder
	fmt.Fprintf(&options, "标签 %q 存在多个匹配，请用 ID 指定", amb.Name)
	for _, c := range amb.Candidates {
		fmt.Fprintf(&options, "\n  --%s %d   分类=%q 路径=%q", flag, c.ID, c.Category, c.Path)
	}
	return &tagChoiceError{cause: err, message: options.String()}
}

func CategoryID(a *app.App, cmd *cobra.Command, flag string, args []string) (uint, error) {
	ref, err := selector(cmd.Flags(), args, flag, "category-name")
	if err != nil {
		return 0, err
	}
	id, err := a.Category.ResolveCategoryID(ref)
	var amb *category.AmbiguousCategoryError
	if !errors.As(err, &amb) {
		return id, err
	}
	var options strings.Builder
	for _, c := range amb.Candidates {
		fmt.Fprintf(&options, "\n  --%s %d   名称=%q", flag, c.CategoryID, c.CategoryName)
	}
	return 0, fmt.Errorf("%w，请用 ID 指定%s", err, options.String())
}
