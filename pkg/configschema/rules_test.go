package configschema

import (
	"reflect"
	"testing"
)

func findRule(t *testing.T, rules []Rule, kind RuleKind) Rule {
	t.Helper()
	for _, r := range rules {
		if r.Kind == kind {
			return r
		}
	}
	t.Fatalf("规则组中缺少 kind %q：%+v", kind, rules)
	return Rule{}
}

func kindsOf(rules []Rule) []string {
	kinds := make([]string, 0, len(rules))
	for _, r := range rules {
		kinds = append(kinds, string(r.Kind))
	}
	return kinds
}

func TestRulesOfDecomposition(t *testing.T) {
	t.Run("Int 单值带排他下界与 Shift", func(t *testing.T) {
		rs := RulesOf(InputBoxDescriptor{
			ValueType: ValueInt,
			Container: ContainerSingle,
			Constraint: InputBoxConstraintDescriptor{IntConstraint: &IntConstraintDescriptor{
				Min: Ptr(0.0), MinExclusive: true, Shift: 1,
			}},
		})
		if got := kindsOf(rs.Rules); !reflect.DeepEqual(got, []string{"int", "int_range"}) {
			t.Fatalf("Rules 应为 [int int_range]，实际为 %v", got)
		}
		r := findRule(t, rs.Rules, RuleIntRange)
		if r.Params["shift"] != "1" || r.Params["min"] != "0" || r.Params["min_exclusive"] != "true" {
			t.Fatalf("int_range 参数不符：%+v", r.Params)
		}
		if _, hasMax := r.Params["max"]; hasMax {
			t.Fatalf("未声明上界不应输出 max 参数：%+v", r.Params)
		}
		if r.Role != RoleValidate {
			t.Fatalf("int_range 角色应为 validate，实际为 %q", r.Role)
		}
	})

	t.Run("String 单值 Required 加 url", func(t *testing.T) {
		rs := RulesOf(InputBoxDescriptor{
			ValueType: ValueString,
			Container: ContainerSingle,
			Constraint: InputBoxConstraintDescriptor{StringConstraint: &StringConstraintDescriptor{
				Required: true, Format: FormatURL,
			}},
		})
		if got := kindsOf(rs.Rules); !reflect.DeepEqual(got, []string{"required", "url"}) {
			t.Fatalf("Rules 应为 [required url]，实际为 %v", got)
		}
	})

	t.Run("String 单值枚举分解 oneof", func(t *testing.T) {
		rs := RulesOf(InputBoxDescriptor{
			ValueType: ValueString,
			Container: ContainerSingle,
			Constraint: InputBoxConstraintDescriptor{StringConstraint: &StringConstraintDescriptor{
				Options: []Option{{Value: "a", Label: "A"}, {Value: "b", Label: "B"}},
			}},
		})
		if got := kindsOf(rs.Rules); !reflect.DeepEqual(got, []string{"oneof"}) {
			t.Fatalf("Rules 应为 [oneof]，实际为 %v", got)
		}
		r := findRule(t, rs.Rules, RuleOneOf)
		if r.Widget != "select" {
			t.Fatalf("oneof 渲染效果应为 select，实际为 %q", r.Widget)
		}
		want := `[{"value":"a","label":"A"},{"value":"b","label":"B"}]`
		if r.Params["options"] != want {
			t.Fatalf("options 参数应为 %s，实际为 %s", want, r.Params["options"])
		}
	})

	t.Run("String 单值 Secret 分解行为指令", func(t *testing.T) {
		rs := RulesOf(InputBoxDescriptor{
			ValueType: ValueString,
			Container: ContainerSingle,
			Constraint: InputBoxConstraintDescriptor{StringConstraint: &StringConstraintDescriptor{
				Secret: true,
			}},
		})
		if got := kindsOf(rs.Rules); !reflect.DeepEqual(got, []string{"secret"}) {
			t.Fatalf("Rules 应为 [secret]，实际为 %v", got)
		}
		r := findRule(t, rs.Rules, RuleSecret)
		if r.Role != RoleBehavior {
			t.Fatalf("secret 角色应为 behavior，实际为 %q", r.Role)
		}
		if r.Widget != "password" {
			t.Fatalf("secret 渲染效果应为 password，实际为 %q", r.Widget)
		}
		if r.Hint == "" {
			t.Fatalf("secret hint must be non-empty")
		}
	})

	t.Run("DynamicArray 项级 regex", func(t *testing.T) {
		rs := RulesOf(InputBoxDescriptor{
			ValueType: ValueString,
			Container: ContainerDynamicArray,
			Constraint: InputBoxConstraintDescriptor{StringConstraint: &StringConstraintDescriptor{
				Format: FormatRegex,
			}},
		})
		if got := kindsOf(rs.Rules); !reflect.DeepEqual(got, []string{"regex"}) {
			t.Fatalf("Rules 应为 [regex]，实际为 %v", got)
		}
	})

	t.Run("空约束只有值类型内建指令", func(t *testing.T) {
		for _, c := range []struct {
			name string
			d    InputBoxDescriptor
			want []string
		}{
			{"Int", InputBoxDescriptor{ValueType: ValueInt, Container: ContainerSingle}, []string{"int"}},
			{"String 无内建", InputBoxDescriptor{ValueType: ValueString, Container: ContainerSingle}, []string{}},
		} {
			t.Run(c.name, func(t *testing.T) {
				rs := RulesOf(c.d)
				if got := kindsOf(rs.Rules); !reflect.DeepEqual(got, c.want) {
					t.Fatalf("Rules 应为 %v，实际为 %v", c.want, got)
				}
			})
		}
	})
}
