package export

import (
	"fmt"
	"os"
	"path/filepath"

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

			target := args[0]
			// 先写同目录临时文件再改名：导出失败时既不截断也不删除用户已有的同名文件。
			tmp, err := os.CreateTemp(filepath.Dir(target), ".tagfile-export-*")
			if err != nil {
				return fmt.Errorf("创建导出文件: %w", err)
			}
			tmpPath := tmp.Name()
			if err := a.Export.ExportToSQL(tmp); err != nil {
				tmp.Close()
				os.Remove(tmpPath)
				return err
			}
			if err := tmp.Close(); err != nil {
				os.Remove(tmpPath)
				return fmt.Errorf("关闭导出文件: %w", err)
			}
			if err := os.Rename(tmpPath, target); err != nil {
				os.Remove(tmpPath)
				return fmt.Errorf("写入导出文件: %w", err)
			}

			fmt.Printf("已导出到: %s\n", target)
			return nil
		},
	}
}
