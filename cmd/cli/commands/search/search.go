package search

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/XingfenD/tag_file/cmd/cli/commands/util"
	"github.com/XingfenD/tag_file/internal/app"
	svcsearch "github.com/XingfenD/tag_file/internal/service/search"
	"github.com/spf13/cobra"
)

func buildTagSearchQuery(include, exclude []string, logic string) svcsearch.SearchQuery {
	var top []svcsearch.SearchCondition
	if len(include) > 0 {
		incConds := make([]svcsearch.SearchCondition, 0, len(include))
		for _, name := range include {
			incConds = append(incConds, svcsearch.SearchCondition{Type: "tag", Op: "has", Value: name})
		}
		if logic == "or" && len(incConds) > 1 {
			top = append(top, svcsearch.SearchCondition{Logic: "or", Conditions: incConds})
		} else {
			top = append(top, incConds...)
		}
	}
	for _, name := range exclude {
		top = append(top, svcsearch.SearchCondition{Type: "tag", Op: "not_has", Value: name})
	}
	return svcsearch.SearchQuery{Logic: "and", Conditions: top}
}

func NewCmd(a *app.App) *cobra.Command {
	searchCmd := &cobra.Command{
		Use:   "search",
		Short: "按标签搜索文件",
		Long: `根据标签搜索已注册的文件。

搜索模式:
  默认 (OR):  文件拥有任一指定标签即匹配
  --and:      文件必须拥有所有指定标签
  --not:      排除拥有指定标签的文件
  --include + --not:  包含某些标签同时排除另一些标签`,
		Run: func(cmd *cobra.Command, args []string) {
			cmd.Help()
		},
	}

	var (
		searchAndFlag bool
		searchOrFlag  bool
		searchNotTags []string
	)

	searchByTagCmd := &cobra.Command{
		Use:   "tag <标签名...>",
		Short: "按标签搜索文件",
		Long:  `根据标签名搜索文件，支持 AND/OR/NOT 逻辑。`,
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			include := args
			exclude := searchNotTags

			if len(include) == 0 && len(exclude) == 0 {
				return fmt.Errorf("请指定要搜索的标签")
			}

			logic := "or"
			if searchAndFlag {
				logic = "and"
			} else if searchOrFlag {
				logic = "or"
			}

			results, err := a.Search.SearchByQuery(buildTagSearchQuery(include, exclude, logic))
			if err != nil {
				return err
			}

			if len(results) == 0 {
				fmt.Println("未找到匹配的文件")
				return nil
			}

			condParts := []string{}
			if len(include) > 0 {
				condParts = append(condParts, fmt.Sprintf("包含: %s (%s)", strings.Join(include, ", "), logic))
			}
			if len(exclude) > 0 {
				condParts = append(condParts, fmt.Sprintf("排除: %s", strings.Join(exclude, ", ")))
			}
			fmt.Printf("搜索条件: %s\n", strings.Join(condParts, ", "))

			for _, r := range results {
				fmt.Printf("\n%s  (%s)\n", r.File.FilePath, util.FormatSize(r.File.FileSize))
				for _, t := range r.Tags {
					fmt.Printf("  [%s] %s\n", t.Category.CategoryName, t.TagName)
				}
			}
			return nil
		},
	}

	searchQueryCmd := &cobra.Command{
		Use:   "query [file]",
		Short: "使用结构化查询搜索文件",
		Long: `使用结构化 JSON 查询搜索文件。支持文件名、标签、标签值、文件大小、文件类型、修改日期等条件。

查询格式为 JSON，可从文件读取或通过 stdin 传入。
支持 AND/OR 逻辑和嵌套条件组。`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var data []byte
			var err error

			if len(args) > 0 {
				data, err = os.ReadFile(args[0])
				if err != nil {
					return fmt.Errorf("读取查询文件失败: %w", err)
				}
			} else {
				data, err = io.ReadAll(os.Stdin)
				if err != nil {
					return fmt.Errorf("读取 stdin 失败: %w", err)
				}
			}

			if len(strings.TrimSpace(string(data))) == 0 {
				return fmt.Errorf("查询内容为空")
			}

			var query svcsearch.SearchQuery
			if err := json.Unmarshal(data, &query); err != nil {
				return fmt.Errorf("无效的查询 JSON: %w", err)
			}

			results, err := a.Search.SearchByQuery(query)
			if err != nil {
				return err
			}

			if len(results) == 0 {
				fmt.Println("未找到匹配的文件")
				return nil
			}

			fmt.Printf("找到 %d 个文件:\n", len(results))
			for _, r := range results {
				fmt.Printf("\n%s  (%s)\n", r.File.FilePath, util.FormatSize(r.File.FileSize))
				for _, t := range r.Tags {
					fmt.Printf("  [%s] %s\n", t.Category.CategoryName, t.TagName)
				}
			}
			return nil
		},
	}

	searchByTagCmd.Flags().BoolVar(&searchAndFlag, "and", false, "文件必须拥有所有指定标签 (AND)")
	searchByTagCmd.Flags().BoolVar(&searchOrFlag, "or", false, "文件拥有任一指定标签 (OR，默认)")
	searchByTagCmd.Flags().StringSliceVar(&searchNotTags, "not", nil, "排除拥有指定标签的文件")

	searchCmd.AddCommand(searchByTagCmd)
	searchCmd.AddCommand(searchQueryCmd)
	return searchCmd
}
