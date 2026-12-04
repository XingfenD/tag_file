package tag

import (
	"fmt"
	"os"
	"strconv"

	"github.com/XingfenD/tag_file/internal/app"
	svctag "github.com/XingfenD/tag_file/internal/service/tag"
	"github.com/spf13/cobra"
)

func NewCmd(a *app.App) *cobra.Command {
	tagCmd := &cobra.Command{
		Use:   "tag",
		Short: "管理标签",
		Long:  `对标签进行增删查操作，标签必须归属于某个分类项。`,
		Run: func(cmd *cobra.Command, args []string) {
			cmd.Help()
		},
	}

	tagAddCmd := &cobra.Command{
		Use:   "add <分类项> <标签名>",
		Short: "新增标签",
		Long:  `在指定分类项下新增一个标签：根标签名全局唯一，嵌套标签在父级下唯一。--parent 可指定父标签。`,
		Args:  cobra.ExactArgs(2),
		Run: func(cmd *cobra.Command, args []string) {
			categoryName := args[0]
			tagName := args[1]
			parentTag, _ := cmd.Flags().GetString("parent")
			tag, err := a.Tag.AddTag(categoryName, tagName, "", parentTag)
			if err != nil {
				fmt.Fprintln(os.Stderr, "错误:", err)
				os.Exit(1)
			}
			fmt.Printf("标签 '%s' 已添加到分类项 '%s' (ID: %d)\n", tag.TagName, categoryName, tag.TagID)
		},
	}

	tagRemoveCmd := &cobra.Command{
		Use:   "remove <标签名>",
		Short: "删除标签",
		Long:  `删除指定名称的标签。若多个分类项下有同名标签，将全部删除。`,
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			name := args[0]
			count, err := a.Tag.RemoveTag(name)
			if err != nil {
				fmt.Fprintln(os.Stderr, "错误:", err)
				os.Exit(1)
			}
			fmt.Printf("已删除 %d 个标签 '%s'\n", count, name)
		},
	}

	tagUpdateCmd := &cobra.Command{
		Use:   "update <标签ID>",
		Short: "更新标签",
		Long:  `更新标签的名称、描述或父标签。--name 新名称，--desc 新描述，--parent 新父标签名。`,
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			id, err := strconv.ParseUint(args[0], 10, 32)
			if err != nil {
				fmt.Fprintln(os.Stderr, "错误: 无效的标签ID")
				os.Exit(1)
			}
			newName, _ := cmd.Flags().GetString("name")
			newDesc, _ := cmd.Flags().GetString("desc")
			var newDescPtr *string
			if cmd.Flags().Changed("desc") {
				newDescPtr = &newDesc
			}
			newParent, _ := cmd.Flags().GetString("parent")
			var newParentPtr *string
			if cmd.Flags().Changed("parent") {
				newParentPtr = &newParent
			}
			tag, err := a.Tag.UpdateTag(uint(id), newName, newDescPtr, newParentPtr)
			if err != nil {
				fmt.Fprintln(os.Stderr, "错误:", err)
				os.Exit(1)
			}
			fmt.Printf("标签 '%s' (ID: %d) 已更新\n", tag.TagName, tag.TagID)
		},
	}

	tagListCmd := &cobra.Command{
		Use:   "list [分类项]",
		Short: "列出标签",
		Long:  `列出标签，可选按分类项过滤。--tree 以树形展示。支持 --limit/--offset 分页。`,
		Args:  cobra.MaximumNArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			tree, _ := cmd.Flags().GetBool("tree")
			var categoryName string
			if len(args) > 0 {
				categoryName = args[0]
			}

			if tree {
				nodes, err := a.Tag.ListTagTree(categoryName)
				if err != nil {
					fmt.Fprintln(os.Stderr, "错误:", err)
					os.Exit(1)
				}
				if len(nodes) == 0 {
					fmt.Println("暂无标签")
					return
				}
				printTagTree(nodes, "")
				return
			}

			limit, _ := cmd.Flags().GetInt("limit")
			offset, _ := cmd.Flags().GetInt("offset")
			list, total, err := a.Tag.ListTags(categoryName, offset, limit)
			if err != nil {
				fmt.Fprintln(os.Stderr, "错误:", err)
				os.Exit(1)
			}
			if len(list) == 0 {
				fmt.Println("暂无标签")
				return
			}
			if categoryName != "" {
				fmt.Printf("%-4s %-20s %s\n", "ID", "名称", "描述")
				for _, t := range list {
					fmt.Printf("%-4d %-20s %s\n", t.TagID, t.TagName, t.Description)
				}
			} else {
				fmt.Printf("%-4s %-20s %-20s %s\n", "ID", "名称", "分类项", "描述")
				for _, t := range list {
					fmt.Printf("%-4d %-20s %-20s %s\n", t.TagID, t.TagName, t.Category.CategoryName, t.Description)
				}
			}
			if limit > 0 {
				fmt.Printf("--- %d/%d ---\n", len(list), total)
			}
		},
	}

	tagValueCmd := &cobra.Command{
		Use:   "value",
		Short: "管理标签值",
		Long:  `管理标签的预定义值列表，如 "作者" 标签的值 "张三"。`,
		Run: func(cmd *cobra.Command, args []string) {
			cmd.Help()
		},
	}

	tagValueAddCmd := &cobra.Command{
		Use:   "add <标签名> <值>",
		Short: "添加标签值",
		Long:  `为指定标签添加一个可选值。`,
		Args:  cobra.ExactArgs(2),
		Run: func(cmd *cobra.Command, args []string) {
			val, err := a.Tag.AddTagValue(args[0], args[1])
			if err != nil {
				fmt.Fprintln(os.Stderr, "错误:", err)
				os.Exit(1)
			}
			fmt.Printf("标签值 '%s' 已添加 (ID: %d)\n", val.Value, val.ValueID)
		},
	}

	tagValueRemoveCmd := &cobra.Command{
		Use:   "remove <标签名> <值>",
		Short: "删除标签值",
		Long:  `删除指定标签的一个值。`,
		Args:  cobra.ExactArgs(2),
		Run: func(cmd *cobra.Command, args []string) {
			if err := a.Tag.RemoveTagValue(args[0], args[1]); err != nil {
				fmt.Fprintln(os.Stderr, "错误:", err)
				os.Exit(1)
			}
			fmt.Printf("标签值 '%s' 已删除\n", args[1])
		},
	}

	tagValueListCmd := &cobra.Command{
		Use:   "list <标签名>",
		Short: "列出标签值",
		Long:  `列出指定标签的所有可选值。`,
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			vals, err := a.Tag.ListTagValues(args[0])
			if err != nil {
				fmt.Fprintln(os.Stderr, "错误:", err)
				os.Exit(1)
			}
			if len(vals) == 0 {
				fmt.Println("暂无标签值")
				return
			}
			fmt.Printf("%-4s %s\n", "ID", "值")
			for _, v := range vals {
				fmt.Printf("%-4d %s\n", v.ValueID, v.Value)
			}
		},
	}

	tagAddCmd.Flags().String("parent", "", "父标签名")
	tagUpdateCmd.Flags().String("name", "", "新标签名")
	tagUpdateCmd.Flags().String("desc", "", "新描述")
	tagUpdateCmd.Flags().String("parent", "", "新父标签名")
	tagListCmd.Flags().Bool("tree", false, "树形展示")
	tagListCmd.Flags().Int("limit", 0, "分页条数")
	tagListCmd.Flags().Int("offset", 0, "分页偏移")
	tagCmd.AddCommand(tagAddCmd)
	tagCmd.AddCommand(tagUpdateCmd)
	tagCmd.AddCommand(tagRemoveCmd)
	tagCmd.AddCommand(tagListCmd)
	tagCmd.AddCommand(tagValueCmd)
	tagValueCmd.AddCommand(tagValueAddCmd)
	tagValueCmd.AddCommand(tagValueRemoveCmd)
	tagValueCmd.AddCommand(tagValueListCmd)
	return tagCmd
}

func printTagTree(nodes []svctag.TagTreeNode, prefix string) {
	for i, n := range nodes {
		isLast := i == len(nodes)-1
		branch := "├── "
		nextPrefix := "│   "
		if isLast {
			branch = "└── "
			nextPrefix = "    "
		}
		fmt.Printf("%s%s%s\n", prefix, branch, n.Tag.TagName)
		if len(n.Children) > 0 {
			printTagTree(n.Children, prefix+nextPrefix)
		}
	}
}
