package file

import (
	"encoding/json"

	"github.com/XingfenD/tag_file/pkg/configschema"
)

var defaultExcludePatterns = []string{
	`^\$RECYCLE\.BIN$`,
	`^System Volume Information$`,
	`^\.`,
}

// 扫描相关配置键的块注册。Default 由 defaultExcludePatterns 序列化而来，
// 种子播种与设置页读取都取这里的声明，避免两处各写一份排除规则。
func init() {
	excludeDefault, _ := json.Marshal(defaultExcludePatterns)

	configschema.RegisterBlock(configschema.ConfigBlockDescriptor{
		ID:    "scan",
		Title: "扫描设置",
		Order: 1,
		InputBoxDescriptorList: []*configschema.InputBoxDescriptor{
			{
				Key:         "scan_exclude",
				Label:       "扫描排除规则",
				Description: "按文件或目录名匹配的正则表达式（例如 `^\\.` 忽略隐藏文件）",
				ValueType:   configschema.ValueString,
				Container:   configschema.ContainerDynamicArray,
				Default:     string(excludeDefault),
				Constraint: configschema.InputBoxConstraintDescriptor{
					StringConstraint: &configschema.StringConstraintDescriptor{Format: configschema.FormatRegex},
				},
			},
		},
	})
}
