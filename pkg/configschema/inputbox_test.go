package configschema

import (
	"testing"
)

func TestInputBoxDescriptor_IsRequired(t *testing.T) {
	cases := []struct {
		name string
		d    InputBoxDescriptor
		want bool
	}{
		{"Int Single", InputBoxDescriptor{ValueType: ValueInt, Container: ContainerSingle}, true},
		{"Int DynamicArray", InputBoxDescriptor{ValueType: ValueInt, Container: ContainerDynamicArray}, false},
		{"String 无约束", InputBoxDescriptor{ValueType: ValueString, Container: ContainerSingle}, false},
		{"String Required", InputBoxDescriptor{
			ValueType: ValueString, Container: ContainerSingle,
			Constraint: InputBoxConstraintDescriptor{StringConstraint: &StringConstraintDescriptor{Required: true}},
		}, true},
		{"String 枚举无空选项", InputBoxDescriptor{
			ValueType: ValueString, Container: ContainerSingle,
			Constraint: InputBoxConstraintDescriptor{StringConstraint: &StringConstraintDescriptor{
				Options: []Option{{Value: "a", Label: "A"}},
			}},
		}, true},
		{"String 枚举含空选项", InputBoxDescriptor{
			ValueType: ValueString, Container: ContainerSingle,
			Constraint: InputBoxConstraintDescriptor{StringConstraint: &StringConstraintDescriptor{
				Options: []Option{{Value: "", Label: "空"}, {Value: "a", Label: "A"}},
			}},
		}, false},
		{"String Pattern 不要求非空", InputBoxDescriptor{
			ValueType: ValueString, Container: ContainerSingle,
			Constraint: InputBoxConstraintDescriptor{StringConstraint: &StringConstraintDescriptor{Pattern: PatternURL}},
		}, false},
		{"String DynamicArray Required", InputBoxDescriptor{
			ValueType: ValueString, Container: ContainerDynamicArray,
			Constraint: InputBoxConstraintDescriptor{StringConstraint: &StringConstraintDescriptor{Required: true}},
		}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.d.IsRequired(); got != c.want {
				t.Errorf("IsRequired() = %v, want %v", got, c.want)
			}
		})
	}
}

func TestValidateDescriptor(t *testing.T) {
	cases := []struct {
		name string
		d    InputBoxDescriptor
		ok   bool
	}{
		{"未知值类型", InputBoxDescriptor{ValueType: "Float", Container: ContainerSingle}, false},
		{"未知容器类型", InputBoxDescriptor{ValueType: ValueInt, Container: "Matrix"}, false},
		{"Int 配 StringConstraint", InputBoxDescriptor{
			ValueType:  ValueInt,
			Container:  ContainerSingle,
			Constraint: InputBoxConstraintDescriptor{StringConstraint: &StringConstraintDescriptor{}},
		}, false},
		{"String 配 IntConstraint", InputBoxDescriptor{
			ValueType:  ValueString,
			Container:  ContainerSingle,
			Constraint: InputBoxConstraintDescriptor{IntConstraint: &IntConstraintDescriptor{}},
		}, false},
		{"Shift 为负", InputBoxDescriptor{
			ValueType:  ValueInt,
			Container:  ContainerSingle,
			Constraint: InputBoxConstraintDescriptor{IntConstraint: &IntConstraintDescriptor{Shift: -1}},
		}, false},
		{"Min 大于 Max", InputBoxDescriptor{
			ValueType:  ValueInt,
			Container:  ContainerSingle,
			Constraint: InputBoxConstraintDescriptor{IntConstraint: &IntConstraintDescriptor{Min: Ptr(9.0), Max: Ptr(1.0)}},
		}, false},
		{"Min 等于 Max 且开区间", InputBoxDescriptor{
			ValueType:  ValueInt,
			Container:  ContainerSingle,
			Constraint: InputBoxConstraintDescriptor{IntConstraint: &IntConstraintDescriptor{Min: Ptr(1.0), Max: Ptr(1.0), MinExclusive: true}},
		}, false},
		{"Min 等于 Max 且闭区间", InputBoxDescriptor{
			ValueType:  ValueInt,
			Container:  ContainerSingle,
			Constraint: InputBoxConstraintDescriptor{IntConstraint: &IntConstraintDescriptor{Min: Ptr(1.0), Max: Ptr(1.0)}},
		}, true},
		{"Pattern 正则非法", InputBoxDescriptor{
			ValueType:  ValueString,
			Container:  ContainerSingle,
			Constraint: InputBoxConstraintDescriptor{StringConstraint: &StringConstraintDescriptor{Pattern: StringPattern{Expr: "("}}},
		}, false},
		{"Pattern 仅有 Message 无 Expr", InputBoxDescriptor{
			ValueType:  ValueString,
			Container:  ContainerSingle,
			Constraint: InputBoxConstraintDescriptor{StringConstraint: &StringConstraintDescriptor{Pattern: StringPattern{Message: "格式错误"}}},
		}, false},
		{"Single 配 Pattern", InputBoxDescriptor{
			ValueType:  ValueString,
			Container:  ContainerSingle,
			Constraint: InputBoxConstraintDescriptor{StringConstraint: &StringConstraintDescriptor{Pattern: PatternURL}},
		}, true},
		{"DynamicArray 配 Pattern", InputBoxDescriptor{
			ValueType:  ValueString,
			Container:  ContainerDynamicArray,
			Constraint: InputBoxConstraintDescriptor{StringConstraint: &StringConstraintDescriptor{Pattern: StringPattern{Expr: `^[a-z]+$`}}},
		}, true},
		{"Single 配 ValidRegex", InputBoxDescriptor{
			ValueType:  ValueString,
			Container:  ContainerSingle,
			Constraint: InputBoxConstraintDescriptor{StringConstraint: &StringConstraintDescriptor{ValidRegex: true}},
		}, true},
		{"DynamicArray 配 ValidRegex", InputBoxDescriptor{
			ValueType:  ValueString,
			Container:  ContainerDynamicArray,
			Constraint: InputBoxConstraintDescriptor{StringConstraint: &StringConstraintDescriptor{ValidRegex: true}},
		}, true},
		{"DynamicArray 配 Required", InputBoxDescriptor{
			ValueType:  ValueString,
			Container:  ContainerDynamicArray,
			Constraint: InputBoxConstraintDescriptor{StringConstraint: &StringConstraintDescriptor{Required: true}},
		}, false},
		{"DynamicArray 配 Options", InputBoxDescriptor{
			ValueType:  ValueString,
			Container:  ContainerDynamicArray,
			Constraint: InputBoxConstraintDescriptor{StringConstraint: &StringConstraintDescriptor{Options: []Option{{Value: "a", Label: "A"}}}},
		}, false},
		{"DynamicArray 配 Secret", InputBoxDescriptor{
			ValueType:  ValueString,
			Container:  ContainerDynamicArray,
			Constraint: InputBoxConstraintDescriptor{StringConstraint: &StringConstraintDescriptor{Secret: true}},
		}, false},
		{"Options 配 Secret", InputBoxDescriptor{
			ValueType: ValueString,
			Container: ContainerSingle,
			Constraint: InputBoxConstraintDescriptor{StringConstraint: &StringConstraintDescriptor{
				Options: []Option{{Value: "a", Label: "A"}},
				Secret:  true,
			}},
		}, false},
		{"Options 值重复", InputBoxDescriptor{
			ValueType: ValueString,
			Container: ContainerSingle,
			Constraint: InputBoxConstraintDescriptor{StringConstraint: &StringConstraintDescriptor{
				Options: []Option{{Value: "a", Label: "A"}, {Value: "a", Label: "又 A"}},
			}},
		}, false},
		{"合法 Int 边界与 Shift", InputBoxDescriptor{
			ValueType: ValueInt,
			Container: ContainerSingle,
			Constraint: InputBoxConstraintDescriptor{IntConstraint: &IntConstraintDescriptor{
				Min: Ptr(0.0), MinExclusive: true, Shift: 1,
			}},
		}, true},
		{"合法 Secret", InputBoxDescriptor{
			ValueType:  ValueString,
			Container:  ContainerSingle,
			Constraint: InputBoxConstraintDescriptor{StringConstraint: &StringConstraintDescriptor{Secret: true}},
		}, true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := validateDescriptor(c.d)
			if c.ok {
				if err != nil {
					t.Fatalf("期望描述符合法，实际报错: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("期望描述符非法，实际放行")
			}
			if err.Error() == "" {
				t.Fatalf("错误文案不能为空")
			}
		})
	}
}
