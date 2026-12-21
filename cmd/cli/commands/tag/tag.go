package tag

import (
	"fmt"

	"github.com/XingfenD/tag_file/cmd/cli/commands/util"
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
		Use:   "add [分类项名或ID] <标签名>",
		Short: "新增标签",
		Long:  `在指定分类项下新增一个标签：根标签名全局唯一，嵌套标签在父级下唯一。分类与父标签均可按名称或 ID 定位。`,
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			tagName := args[len(args)-1]
			categoryID, err := util.CategoryID(a, cmd, "category-id", args[:len(args)-1])
			if err != nil {
				return err
			}
			parentID, err := util.ParentID(a, cmd, categoryID)
			if err != nil {
				return err
			}
			tag, err := a.Tag.AddTag(categoryID, tagName, "", parentID)
			if err != nil {
				return err
			}
			fmt.Printf("标签 '%s' 已添加 (ID: %d)\n", tag.TagName, tag.TagID)
			return nil
		},
	}

	tagRemoveCmd := &cobra.Command{
		Use:   "remove [标签名或ID]",
		Short: "删除标签",
		Long:  `删除指定标签。匹配多个标签时列出候选及定位参数。`,
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			tagID, err := util.TagID(a, cmd, args)
			if err != nil {
				return err
			}
			if err := a.Tag.RemoveTagByID(tagID); err != nil {
				return err
			}
			fmt.Printf("已删除标签 (ID: %d)\n", tagID)
			return nil
		},
	}

	tagUpdateCmd := &cobra.Command{
		Use:   "update [标签名或ID]",
		Short: "更新标签",
		Long:  `更新标签的名称、描述或父标签。--name 新名称，--desc 新描述，--parent 新父标签名或 ID（留空移到顶级）或 --parent-id；名称有歧义时用 --tag-id 定位。`,
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			current, err := util.ResolveTag(a, cmd, args)
			if err != nil {
				return err
			}
			newName, _ := cmd.Flags().GetString("name")
			newDesc, _ := cmd.Flags().GetString("desc")
			var newDescPtr *string
			if cmd.Flags().Changed("desc") {
				newDescPtr = &newDesc
			}
			var newParentPtr *uint
			if util.ParentSpecified(cmd) {
				parentID, err := util.ParentID(a, cmd, current.CategoryID)
				if err != nil {
					return err
				}
				newParentPtr = &parentID
			}
			tag, err := a.Tag.UpdateTag(current.TagID, newName, newDescPtr, newParentPtr)
			if err != nil {
				return err
			}
			fmt.Printf("标签 '%s' (ID: %d) 已更新\n", tag.TagName, tag.TagID)
			return nil
		},
	}

	tagListCmd := &cobra.Command{
		Use:   "list [分类项名或ID]",
		Short: "列出标签",
		Long:  `列出标签，可选按分类项过滤（--category-id 按 ID 过滤）。--tree 以树形展示。支持 --limit/--offset 分页。`,
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			tree, _ := cmd.Flags().GetBool("tree")
			categoryID := uint(0)
			if cmd.Flags().Changed("category-id") || cmd.Flags().Changed("category-name") || len(args) > 0 {
				id, err := util.CategoryID(a, cmd, "category-id", args)
				if err != nil {
					return err
				}
				categoryID = id
			}

			if tree {
				nodes, err := a.Tag.ListTagTree(categoryID)
				if err != nil {
					return err
				}
				if len(nodes) == 0 {
					fmt.Println("暂无标签")
					return nil
				}
				printTagTree(nodes, "")
				return nil
			}

			limit, _ := cmd.Flags().GetInt("limit")
			offset, _ := cmd.Flags().GetInt("offset")
			list, total, err := a.Tag.ListTagsByCategoryID(categoryID, offset, limit)
			if err != nil {
				return err
			}
			if len(list) == 0 {
				fmt.Println("暂无标签")
				return nil
			}
			if categoryID > 0 {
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
			return nil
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
		Use:   "add [标签名或ID] <值>",
		Short: "添加标签值",
		Long:  `为指定标签添加一个可选值。数字同时匹配名称和 ID。`,
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			value := args[len(args)-1]
			tagID, err := util.TagID(a, cmd, args[:len(args)-1])
			if err != nil {
				return err
			}
			val, err := a.Tag.AddTagValueByID(tagID, value)
			if err != nil {
				return err
			}
			fmt.Printf("标签值 '%s' 已添加 (ID: %d)\n", val.Value, val.ValueID)
			return nil
		},
	}

	tagValueRemoveCmd := &cobra.Command{
		Use:   "remove [标签名或ID] <值>",
		Short: "删除标签值",
		Long:  `删除指定标签的一个值。数字同时匹配名称和 ID。`,
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			value := args[len(args)-1]
			tagID, err := util.TagID(a, cmd, args[:len(args)-1])
			if err != nil {
				return err
			}
			if err := a.Tag.RemoveTagValueByID(tagID, value); err != nil {
				return err
			}
			fmt.Printf("标签值 '%s' 已删除\n", value)
			return nil
		},
	}

	tagValueListCmd := &cobra.Command{
		Use:   "list [标签名或ID]",
		Short: "列出标签值",
		Long:  `列出指定标签的所有可选值。数字同时匹配名称和 ID。`,
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			tagID, err := util.TagID(a, cmd, args)
			if err != nil {
				return err
			}
			vals, err := a.Tag.ListTagValuesByID(tagID)
			if err != nil {
				return err
			}
			if len(vals) == 0 {
				fmt.Println("暂无标签值")
				return nil
			}
			fmt.Printf("%-4s %s\n", "ID", "值")
			for _, v := range vals {
				fmt.Printf("%-4d %s\n", v.ValueID, v.Value)
			}
			return nil
		},
	}

	for _, c := range []*cobra.Command{tagAddCmd, tagListCmd} {
		util.CategoryFlags(c, "category-id")
	}
	for _, c := range []*cobra.Command{tagAddCmd, tagUpdateCmd} {
		util.ParentFlags(c)
	}
	for _, c := range []*cobra.Command{tagRemoveCmd, tagUpdateCmd, tagValueAddCmd, tagValueRemoveCmd, tagValueListCmd} {
		util.TagFlags(c)
	}
	tagUpdateCmd.Flags().String("name", "", "新标签名")
	tagUpdateCmd.Flags().String("desc", "", "新描述")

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
