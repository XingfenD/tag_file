package configschema

import (
	"testing"
)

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

func TestIsSecret(t *testing.T) {
	secret := &InputBoxDescriptor{
		ValueType:  ValueString,
		Container:  ContainerSingle,
		Constraint: InputBoxConstraintDescriptor{StringConstraint: &StringConstraintDescriptor{Secret: true}},
	}
	if !secret.IsSecret() {
		t.Fatalf("Single+String+Secret 应识别为 secret")
	}

	dynSecret := &InputBoxDescriptor{
		ValueType:  ValueString,
		Container:  ContainerDynamicArray,
		Constraint: InputBoxConstraintDescriptor{StringConstraint: &StringConstraintDescriptor{Secret: true}},
	}
	if dynSecret.IsSecret() {
		t.Fatalf("DynamicArray+Secret 不应识别为 secret")
	}

	intSecret := &InputBoxDescriptor{
		ValueType:  ValueInt,
		Container:  ContainerSingle,
		Constraint: InputBoxConstraintDescriptor{StringConstraint: &StringConstraintDescriptor{Secret: true}},
	}
	if intSecret.IsSecret() {
		t.Fatalf("Int+Secret 不应识别为 secret")
	}
}
