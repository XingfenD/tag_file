package main

import (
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
	"github.com/XingfenD/tag_file/pkg/storage"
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
	if err := bootstrap.InitDB(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	application := app.New(storage.GetDB())
	application.Boot(bootstrap.LedgerPath())
	if err := newRootCmd(application).Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
