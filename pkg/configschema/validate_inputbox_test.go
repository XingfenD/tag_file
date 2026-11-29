package configschema_test

import (
	"testing"

	"github.com/XingfenD/tag_file/pkg/configschema"
)

// TestValidate 迁移旧 validate_test.go 的全部语义到 InputBoxDescriptor
// 模型（旧文件已删除）。errMsg 非空时断言逐字相等；为空只断言
// 通过/失败——错误文案的逐字形态由 rules_test.go 的 Check 级测试钉死。
func TestValidate(t *testing.T) {
	cases := []struct {
		name   string
		d      configschema.InputBoxDescriptor
		value  string
		ok     bool
		errMsg string
	}{
		// string
		{"string 空串合法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle}, "", true, ""},
		{"string pattern 命中", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Pattern: `^[a-z]+$`}}}, "abc", true, ""},
		{"string pattern 不命中", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Pattern: `^[a-z]+$`}}}, "A1", false, ""},
		{"string 空串跳过 pattern", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Pattern: `^[a-z]+$`}}}, "", true, ""},
		{"required 空串拒绝", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Required: true}}}, "", false, "取值不能为空"},

		// url：细分文案与旧 validateURL 逐字一致。
		{"url 合法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Format: configschema.FormatURL}}}, "http://127.0.0.1:11434", true, ""},
		{"url 空串非法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Format: configschema.FormatURL}}}, "", false, "取值必须是 http 或 https 地址，不能为空"},
		{"url 无 scheme 非法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Format: configschema.FormatURL}}}, "127.0.0.1:11434", false, "取值必须是合法的 http 或 https 地址"},
		{"url ftp 非法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Format: configschema.FormatURL}}}, "ftp://x/y", false, "取值必须以 http:// 或 https:// 开头"},

		// int：闭区间边界。
		{"int 闭区间收 64", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{IntConstraint: &configschema.IntConstraintDescriptor{Min: configschema.Ptr(1.0), Max: configschema.Ptr(64.0)}}}, "64", true, ""},
		{"int 越上界拒 65", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{IntConstraint: &configschema.IntConstraintDescriptor{Min: configschema.Ptr(1.0), Max: configschema.Ptr(64.0)}}}, "65", false, "取值超出合法范围，应为 [1, 64]"},
		{"int 非数字拒", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle}, "not-a-number", false, "取值必须是整数"},
		{"int 拒 NaN", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle}, "NaN", false, "取值必须是整数"},
		{"int 拒 +Inf", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle}, "+Inf", false, "取值必须是整数"},

		// 定点数（Shift=1：存储整数 1 = 显示 0.1）。边界在显示单位上判定，
		// 非整数 wire（"0.5"）按「取值必须是整数」拒绝。
		{"定点数存储 1 即 0.1 通过", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{IntConstraint: &configschema.IntConstraintDescriptor{Min: configschema.Ptr(0.0), MinExclusive: true, Shift: 1}}}, "1", true, ""},
		{"定点数拒边界 0", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{IntConstraint: &configschema.IntConstraintDescriptor{Min: configschema.Ptr(0.0), MinExclusive: true, Shift: 1}}}, "0", false, "取值超出合法范围，应为 (0, +∞)"},
		{"定点数拒非整数 wire", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{IntConstraint: &configschema.IntConstraintDescriptor{Min: configschema.Ptr(0.0), MinExclusive: true, Shift: 1}}}, "0.5", false, "取值必须是整数"},
		{"定点数拒负数", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{IntConstraint: &configschema.IntConstraintDescriptor{Min: configschema.Ptr(0.0), MinExclusive: true, Shift: 1}}}, "-1", false, "取值超出合法范围，应为 (0, +∞)"},

		// bool
		{"bool 只认 true", configschema.InputBoxDescriptor{ValueType: configschema.ValueBool, Container: configschema.ContainerSingle}, "true", true, ""},
		{"bool 只认 false", configschema.InputBoxDescriptor{ValueType: configschema.ValueBool, Container: configschema.ContainerSingle}, "false", true, ""},
		{"bool 拒大写 TRUE", configschema.InputBoxDescriptor{ValueType: configschema.ValueBool, Container: configschema.ContainerSingle}, "TRUE", false, "取值只能是 true 或 false"},

		// oneof
		{"oneof 命中选项", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{
				Options: []configschema.Option{{Value: "a", Label: "A"}, {Value: "b", Label: "B"}},
			}}}, "b", true, ""},
		{"oneof 未命中", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{
				Options: []configschema.Option{{Value: "a", Label: "A"}, {Value: "b", Label: "B"}},
			}}}, "c", false, "取值必须是以下之一: a、b"},

		// DynamicArray + regex：项级失败拼「第 %d 项%s」。
		{"动态数组合法正则", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerDynamicArray,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Format: configschema.FormatRegex}}}, `["^\\.","^x$"]`, true, ""},
		{"动态数组空数组合法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerDynamicArray,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Format: configschema.FormatRegex}}}, `[]`, true, ""},
		{"动态数组非 JSON 拒", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerDynamicArray,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Format: configschema.FormatRegex}}}, `not json`, false, `取值必须是 JSON 字符串数组，例如 ["a","b"]`},
		{"动态数组非数组 JSON 拒", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerDynamicArray,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Format: configschema.FormatRegex}}}, `{"a":1}`, false, `取值必须是 JSON 字符串数组，例如 ["a","b"]`},
		{"动态数组 JSON null 拒", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerDynamicArray}, `null`, false, `取值必须是 JSON 字符串数组，例如 ["a","b"]`},
		{"动态数组非法正则项拒", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerDynamicArray,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Format: configschema.FormatRegex}}}, `["("]`, false, "第 1 项不是合法的正则表达式"},
		{"动态数组第二项非法正则", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerDynamicArray,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Format: configschema.FormatRegex}}}, `["^x$","("]`, false, "第 2 项不是合法的正则表达式"},

		// DynamicArray + item_count：容器级项数界限。
		{"项数超上限拒", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerDynamicArray,
			DynamicListConstraint: &configschema.DynamicListConstraintDescriptor{MaxItems: configschema.Ptr(1)}}, `["a","b"]`, false, "项数不能多于 1"},
		{"项数合规通过", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerDynamicArray,
			DynamicListConstraint: &configschema.DynamicListConstraintDescriptor{MaxItems: configschema.Ptr(1)}}, `["a"]`, true, ""},
		{"项数低于下限拒", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerDynamicArray,
			DynamicListConstraint: &configschema.DynamicListConstraintDescriptor{MinItems: configschema.Ptr(1)}}, `[]`, false, "项数不能少于 1"},

		// Array 定长：fixed_arity + 逐位约束。
		{"定长数组长度符合通过", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerArray,
			Constraint: configschema.InputBoxConstraintDescriptor{IntConstraintList: []*configschema.IntConstraintDescriptor{{}, {}}}}, `["1","2"]`, true, ""},
		{"定长数组长度不足拒", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerArray,
			Constraint: configschema.InputBoxConstraintDescriptor{IntConstraintList: []*configschema.IntConstraintDescriptor{{}, {}}}}, `["1"]`, false, "需要恰好 2 项"},
		{"定长逐位约束通过", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerArray,
			Constraint: configschema.InputBoxConstraintDescriptor{IntConstraintList: []*configschema.IntConstraintDescriptor{
				{Min: configschema.Ptr(1.0)}, {Max: configschema.Ptr(9.0)},
			}}}, `["5","5"]`, true, ""},
		{"定长逐位约束位 0 拒", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerArray,
			Constraint: configschema.InputBoxConstraintDescriptor{IntConstraintList: []*configschema.IntConstraintDescriptor{
				{Min: configschema.Ptr(1.0)}, {Max: configschema.Ptr(9.0)},
			}}}, `["0","5"]`, false, "第 1 项取值超出合法范围，应为 [1, +∞)"},
		{"定长逐位约束位 1 拒", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerArray,
			Constraint: configschema.InputBoxConstraintDescriptor{IntConstraintList: []*configschema.IntConstraintDescriptor{
				{Min: configschema.Ptr(1.0)}, {Max: configschema.Ptr(9.0)},
			}}}, `["1","10"]`, false, "第 2 项取值超出合法范围，应为 (-∞, 9]"},

		// secret / render+behavior：不产生校验语义。
		{"secret 任意串合法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Secret: true}}}, "sk-xxx", true, ""},
		{"secret 空串合法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Secret: true}}}, "", true, ""},
		{"multiline 加 secret 任意串通过", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Multiline: true, Secret: true}}}, "任意\n多行内容", true, ""},

		// 坏描述符：Validate 先于取值报错，与取值无关。
		{"坏描述符合法取值仍报错", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{}}}, "1", false, "约束与值类型/容器类型不匹配"},
		{"坏描述符任意取值报错", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{}}}, "whatever", false, "约束与值类型/容器类型不匹配"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := configschema.Validate(c.d, c.value)
			if c.ok {
				if err != nil {
					t.Fatalf("期望校验通过，实际报错: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("期望校验失败，实际通过")
			}
			if err.Error() == "" {
				t.Fatalf("校验错误文案不能为空")
			}
			if c.errMsg != "" && err.Error() != c.errMsg {
				t.Fatalf("错误文案应为 %q，实际为 %q", c.errMsg, err.Error())
			}
		})
	}
}
