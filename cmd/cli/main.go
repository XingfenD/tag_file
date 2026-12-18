package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/XingfenD/tag_file/cmd/cli/commands/category"
	"github.com/XingfenD/tag_file/cmd/cli/commands/config"
	"github.com/XingfenD/tag_file/cmd/cli/commands/export"
	"github.com/XingfenD/tag_file/cmd/cli/commands/file"
	"github.com/XingfenD/tag_file/cmd/cli/commands/search"
	"github.com/XingfenD/tag_file/cmd/cli/commands/tag"
	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/bootstrap"
	svctag "github.com/XingfenD/tag_file/internal/service/tag"
	"github.com/spf13/cobra"
)

func newRootCmd(a *app.App) *cobra.Command {
	rootCmd := &cobra.Command{
		Use:           "tagfile",
		Short:         "A command-line tool for tagging and searching files",
		SilenceUsage:  true,
		SilenceErrors: true,
		Long: `tagfile is a powerful command-line utility that allows you to tag files
with custom labels and search for files based on those tags. It helps you
organize your files more efficiently without changing their physical location.`,
		Run: func(cmd *cobra.Command, args []string) {
			cmd.Help()
		},
	}
	rootCmd.CompletionOptions.DisableDefaultCmd = false
	rootCmd.AddCommand(category.NewCmd(a))
	rootCmd.AddCommand(tag.NewCmd(a))
	rootCmd.AddCommand(file.NewCmd(a))
	rootCmd.AddCommand(search.NewCmd(a))
	rootCmd.AddCommand(config.NewCmd(a))
	rootCmd.AddCommand(export.NewCmd(a))
	return rootCmd
}

func main() {
	db, err := bootstrap.InitDB()
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}

	application := app.New(db)
	application.Boot()
	if err := newRootCmd(application).Execute(); err != nil {
		var amb *svctag.AmbiguousTagError
		if errors.As(err, &amb) {
			fmt.Fprintf(os.Stderr, "标签 '%s' 存在多个匹配:\n", amb.Name)
			for _, c := range amb.Candidates {
				fmt.Fprintf(os.Stderr, "  ID=%-4d 分类=%s 路径=%s\n", c.ID, c.Category, c.Path)
			}
			fmt.Fprintln(os.Stderr, "请用 --tag-id / --parent-id 指定上表中的 ID 后重试（tagfile tag list 可按分类列出全部标签）")
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}
