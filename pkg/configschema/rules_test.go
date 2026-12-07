package configschema

import (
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

// 规则按 kind 消费，发射顺序不是契约。
func sameKinds(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	counts := make(map[string]int, len(got))
	for _, k := range got {
		counts[k]++
	}
	for _, k := range want {
		counts[k]--
		if counts[k] < 0 {
			return false
		}
	}
	return true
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
		if got := kindsOf(rs.Rules); !sameKinds(got, []string{"int", "int_range"}) {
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

	t.Run("String 单值 Required 加 Pattern", func(t *testing.T) {
		rs := RulesOf(InputBoxDescriptor{
			ValueType: ValueString,
			Container: ContainerSingle,
			Constraint: InputBoxConstraintDescriptor{StringConstraint: &StringConstraintDescriptor{
				Required: true, Pattern: PatternURL,
			}},
		})
		if got := kindsOf(rs.Rules); !sameKinds(got, []string{"required", "pattern"}) {
			t.Fatalf("Rules 应为 [required pattern]，实际为 %v", got)
		}
		r := findRule(t, rs.Rules, RulePattern)
		if r.Params["pattern"] != PatternURL.Expr {
			t.Fatalf("pattern 参数应为 %q，实际为 %q", PatternURL.Expr, r.Params["pattern"])
		}
		if r.Message != PatternURL.Message {
			t.Fatalf("pattern 文案应为 %q，实际为 %q", PatternURL.Message, r.Message)
		}
	})

	t.Run("String 自定义 Pattern 无 Message 使用默认文案", func(t *testing.T) {
		expr := `^[^@\s]+@[^@\s]+\.[^@\s]+$`
		rs := RulesOf(InputBoxDescriptor{
			ValueType: ValueString,
			Container: ContainerSingle,
			Constraint: InputBoxConstraintDescriptor{StringConstraint: &StringConstraintDescriptor{
				Pattern: StringPattern{Expr: expr},
			}},
		})
		if got := kindsOf(rs.Rules); !sameKinds(got, []string{"pattern"}) {
			t.Fatalf("Rules 应为 [pattern]，实际为 %v", got)
		}
		r := findRule(t, rs.Rules, RulePattern)
		if r.Params["pattern"] != expr {
			t.Fatalf("pattern 参数应为 %q，实际为 %q", expr, r.Params["pattern"])
		}
		if r.Message == "" {
			t.Fatalf("pattern 默认文案不能为空")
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
		if got := kindsOf(rs.Rules); !sameKinds(got, []string{"oneof"}) {
			t.Fatalf("Rules 应为 [oneof]，实际为 %v", got)
		}
		r := findRule(t, rs.Rules, RuleOneOf)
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
		if got := kindsOf(rs.Rules); !sameKinds(got, []string{"secret"}) {
			t.Fatalf("Rules 应为 [secret]，实际为 %v", got)
		}
		r := findRule(t, rs.Rules, RuleSecret)
		if r.Role != RoleBehavior {
			t.Fatalf("secret 角色应为 behavior，实际为 %q", r.Role)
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
				ValidRegex: true,
			}},
		})
		if got := kindsOf(rs.Rules); !sameKinds(got, []string{"regex"}) {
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
				if got := kindsOf(rs.Rules); !sameKinds(got, c.want) {
					t.Fatalf("Rules 应为 %v，实际为 %v", c.want, got)
				}
			})
		}
	})
}
