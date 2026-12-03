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

// ConfigBlock declares the scan settings. Default comes from
// defaultExcludePatterns, so seeding and the settings page share one source.
func ConfigBlock() configschema.ConfigBlockDescriptor {
	excludeDefault, _ := json.Marshal(defaultExcludePatterns)

	return configschema.ConfigBlockDescriptor{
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
	}
}
