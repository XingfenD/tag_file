package config

import (
	"fmt"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/spf13/cobra"
)

func NewCmd(a *app.App) *cobra.Command {
	configCmd := &cobra.Command{
		Use:   "config",
		Short: "管理配置项",
		Long:  `管理 tagfile 的全局配置项，如 scan_exclude 等。`,
		Run: func(cmd *cobra.Command, args []string) {
			cmd.Help()
		},
	}

	configSetCmd := &cobra.Command{
		Use:   "set <key> <value>",
		Short: "设置配置项",
		Long:  `设置一个配置项的值，若不存在则自动创建。`,
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := a.Config.Set(args[0], args[1]); err != nil {
				return err
			}
			fmt.Printf("配置 '%s' = '%s'\n", args[0], args[1])
			return nil
		},
	}

	configGetCmd := &cobra.Command{
		Use:   "get <key>",
		Short: "查看配置项",
		Long:  `查看指定配置项的值。`,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := a.Config.Get(args[0])
			if err != nil {
				return err
			}
			fmt.Println(cfg.ConfigValue)
			return nil
		},
	}

	configListCmd := &cobra.Command{
		Use:   "list",
		Short: "列出所有配置项",
		Long:  `列出当前数据库中的所有配置项。支持 --limit/--offset 分页。`,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			limit, _ := cmd.Flags().GetInt("limit")
			offset, _ := cmd.Flags().GetInt("offset")
			list, total, err := a.Config.List(offset, limit)
			if err != nil {
				return err
			}
			if len(list) == 0 {
				fmt.Println("暂无配置项")
				return nil
			}
			fmt.Printf("%-20s %-30s %s\n", "Key", "Value", "描述")
			for _, c := range list {
				fmt.Printf("%-20s %-30s %s\n", c.ConfigName, c.ConfigValue, c.Description)
			}
			if limit > 0 {
				fmt.Printf("--- %d/%d ---\n", len(list), total)
			}
			return nil
		},
	}

	configUnsetCmd := &cobra.Command{
		Use:   "unset <key>",
		Short: "删除配置项",
		Long:  `删除指定配置项。`,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := a.Config.Delete(args[0]); err != nil {
				return err
			}
			fmt.Printf("配置 '%s' 已删除\n", args[0])
			return nil
		},
	}

	configListCmd.Flags().Int("limit", 0, "分页条数")
	configListCmd.Flags().Int("offset", 0, "分页偏移")
	configCmd.AddCommand(configSetCmd)
	configCmd.AddCommand(configGetCmd)
	configCmd.AddCommand(configListCmd)
	configCmd.AddCommand(configUnsetCmd)
	return configCmd
}
