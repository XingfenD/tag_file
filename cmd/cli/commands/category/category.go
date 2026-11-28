package category

import (
	"fmt"
	"os"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/spf13/cobra"
)

func NewCmd(a *app.App) *cobra.Command {
	categoryCmd := &cobra.Command{
		Use:   "category",
		Short: "管理分类项",
		Long:  `对标签分类项进行增删查操作。`,
		Run: func(cmd *cobra.Command, args []string) {
			cmd.Help()
		},
	}

	categoryAddCmd := &cobra.Command{
		Use:   "add <名称>",
		Short: "新增分类项",
		Long:  `新增一个标签分类项，名称全局唯一。`,
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			name := args[0]
			category, err := a.Category.AddCategory(name, "")
			if err != nil {
				fmt.Fprintln(os.Stderr, "错误:", err)
				os.Exit(1)
			}
			fmt.Printf("分类项 '%s' 已创建 (ID: %d)\n", category.CategoryName, category.CategoryID)
		},
	}

	categoryRemoveCmd := &cobra.Command{
		Use:   "remove <名称>",
		Short: "删除分类项",
		Long:  `删除指定名称的分类项，需要先删除该分类项下的所有标签。`,
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			name := args[0]
			if err := a.Category.RemoveCategory(name); err != nil {
				fmt.Fprintln(os.Stderr, "错误:", err)
				os.Exit(1)
			}
			fmt.Printf("分类项 '%s' 已删除\n", name)
		},
	}

	categoryListCmd := &cobra.Command{
		Use:   "list",
		Short: "列出所有分类项",
		Long:  `列出当前数据库中的所有标签分类项。支持 --limit/--offset 分页。`,
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			limit, _ := cmd.Flags().GetInt("limit")
			offset, _ := cmd.Flags().GetInt("offset")
			list, total, err := a.Category.ListCategories(offset, limit)
			if err != nil {
				fmt.Fprintln(os.Stderr, "错误:", err)
				os.Exit(1)
			}
			if len(list) == 0 {
				fmt.Println("暂无分类项")
				return
			}
			fmt.Printf("%-4s %-20s %s\n", "ID", "名称", "描述")
			for _, c := range list {
				fmt.Printf("%-4d %-20s %s\n", c.CategoryID, c.CategoryName, c.Description)
			}
			if limit > 0 {
				fmt.Printf("--- %d/%d ---\n", len(list), total)
			}
		},
	}

	categoryListCmd.Flags().Int("limit", 0, "分页条数")
	categoryListCmd.Flags().Int("offset", 0, "分页偏移")
	categoryCmd.AddCommand(categoryAddCmd)
	categoryCmd.AddCommand(categoryRemoveCmd)
	categoryCmd.AddCommand(categoryListCmd)
	return categoryCmd
}
