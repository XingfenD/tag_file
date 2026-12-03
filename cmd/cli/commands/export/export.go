package export

import (
	"fmt"
	"os"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/spf13/cobra"
)

func NewCmd(a *app.App) *cobra.Command {
	return &cobra.Command{
		Use:   "export [文件路径]",
		Short: "导出数据库为 SQL 文件",
		Long:  `将当前数据库所有表和记录导出为 SQL 文本。不指定路径则输出到标准输出。`,
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return a.Export.ExportToSQL(os.Stdout)
			}

			f, err := os.Create(args[0])
			if err != nil {
				return fmt.Errorf("创建导出文件: %w", err)
			}
			if err := a.Export.ExportToSQL(f); err != nil {
				f.Close()
				// 半截 SQL 文件比没有文件更危险：下次导入会以为它是完整的。
				os.Remove(args[0])
				return err
			}
			if err := f.Close(); err != nil {
				return fmt.Errorf("关闭导出文件: %w", err)
			}

			fmt.Printf("已导出到: %s\n", args[0])
			return nil
		},
	}
}
