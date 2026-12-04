package configschema_test

import (
	"testing"

	"github.com/XingfenD/tag_file/pkg/configschema"
)

// Host keeps the port, so a port-only authority still has a non-empty Host and
// must be refused on its empty hostname.
func TestValidateURLRequiresHostname(t *testing.T) {
	d := configschema.InputBoxDescriptor{
		ValueType: configschema.ValueString,
		Container: configschema.ContainerSingle,
		Constraint: configschema.InputBoxConstraintDescriptor{
			StringConstraint: &configschema.StringConstraintDescriptor{Format: configschema.FormatURL},
		},
	}
	for _, v := range []string{"http://:8080", "https://:443/path"} {
		if err := configschema.Validate(d, v); err == nil {
			t.Errorf("Validate(%q) = nil, want a missing-hostname error", v)
		}
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name  string
		d     configschema.InputBoxDescriptor
		value string
		ok    bool
	}{
		{"string 空串合法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle}, "", true},
		{"required 空串拒绝", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Required: true}}}, "", false},

		{"url 合法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Format: configschema.FormatURL}}}, "http://127.0.0.1:11434", true},
		{"url 空串非法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Format: configschema.FormatURL}}}, "", false},
		{"url 无 scheme 非法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Format: configschema.FormatURL}}}, "127.0.0.1:11434", false},
		{"url ftp 非法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Format: configschema.FormatURL}}}, "ftp://x/y", false},
		{"url 无主机名非法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Format: configschema.FormatURL}}}, "http://", false},

		{"int 闭区间收 64", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{IntConstraint: &configschema.IntConstraintDescriptor{Min: configschema.Ptr(1.0), Max: configschema.Ptr(64.0)}}}, "64", true},
		{"int 越上界拒 65", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{IntConstraint: &configschema.IntConstraintDescriptor{Min: configschema.Ptr(1.0), Max: configschema.Ptr(64.0)}}}, "65", false},
		{"int 非数字拒", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle}, "not-a-number", false},
		{"int 拒 NaN", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle}, "NaN", false},
		{"int 拒 +Inf", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle}, "+Inf", false},

		{"定点数存储 1 即 0.1 通过", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{IntConstraint: &configschema.IntConstraintDescriptor{Min: configschema.Ptr(0.0), MinExclusive: true, Shift: 1}}}, "1", true},
		{"定点数拒边界 0", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{IntConstraint: &configschema.IntConstraintDescriptor{Min: configschema.Ptr(0.0), MinExclusive: true, Shift: 1}}}, "0", false},
		{"定点数拒非整数 wire", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{IntConstraint: &configschema.IntConstraintDescriptor{Min: configschema.Ptr(0.0), MinExclusive: true, Shift: 1}}}, "0.5", false},
		{"定点数拒负数", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{IntConstraint: &configschema.IntConstraintDescriptor{Min: configschema.Ptr(0.0), MinExclusive: true, Shift: 1}}}, "-1", false},

		{"oneof 命中选项", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{
				Options: []configschema.Option{{Value: "a", Label: "A"}, {Value: "b", Label: "B"}},
			}}}, "b", true},
		{"oneof 未命中", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{
				Options: []configschema.Option{{Value: "a", Label: "A"}, {Value: "b", Label: "B"}},
			}}}, "c", false},

		{"动态数组合法正则", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerDynamicArray,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Format: configschema.FormatRegex}}}, `["^\\.","^x$"]`, true},
		{"动态数组空数组合法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerDynamicArray,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Format: configschema.FormatRegex}}}, `[]`, true},
		{"动态数组非 JSON 拒", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerDynamicArray,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Format: configschema.FormatRegex}}}, `not json`, false},
		{"动态数组非数组 JSON 拒", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerDynamicArray,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Format: configschema.FormatRegex}}}, `{"a":1}`, false},
		{"动态数组 JSON null 拒", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerDynamicArray}, `null`, false},
		{"动态数组非法正则项拒", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerDynamicArray,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Format: configschema.FormatRegex}}}, `["("]`, false},
		{"动态数组第二项非法正则", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerDynamicArray,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Format: configschema.FormatRegex}}}, `["^x$","("]`, false},

		{"secret 任意串合法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Secret: true}}}, "sk-xxx", true},
		{"secret 空串合法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Secret: true}}}, "", true},

		{"坏描述符合法取值仍报错", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{}}}, "1", false},
		{"坏描述符任意取值报错", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{}}}, "whatever", false},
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
		})
	}
}
