package configschema

import (
	"errors"
	"fmt"
	"regexp"
)

// ValueType 是输入框取值的基本类型；小数用 Int + Shift 定点表示，存储与传输一律整数。
type ValueType string

const (
	ValueInt    ValueType = "Int"
	ValueString ValueType = "String"
)

// ContainerType 是输入框的容器形态。
type ContainerType string

const (
	ContainerSingle       ContainerType = "Single"
	ContainerDynamicArray ContainerType = "DynamicArray" // 变长：单值约束作用于每个元素
)

// ConfigBlockDescriptor 是一个配置块，注册以块为单位。
type ConfigBlockDescriptor struct {
	ID                     string
	Title                  string
	Order                  int
	InputBoxDescriptorList []*InputBoxDescriptor
}

// InputBoxDescriptor 是一个配置键的元数据。默认值与边界常量由消费方声明。
type InputBoxDescriptor struct {
	Key         string
	Label       string
	Description string
	Default     string // 存储形态
	Unit        string // 展示用，不参与校验
	ShowIf      *Condition
	ValueType   ValueType
	Container   ContainerType
	Constraint  InputBoxConstraintDescriptor
}

// InputBoxConstraintDescriptor 按 ValueType 匹配对应的单值约束（nil 表示无附加约束）。
type InputBoxConstraintDescriptor struct {
	IntConstraint    *IntConstraintDescriptor
	StringConstraint *StringConstraintDescriptor
}

// IntConstraintDescriptor 是 Int 值的边界约束，Min/Max 使用显示单位（存储整数 / 10^Shift）。
type IntConstraintDescriptor struct {
	Min, Max                   *float64
	MinExclusive, MaxExclusive bool
	Shift                      int // 小数位偏移，≥0；0 = 纯整数
}

// StringPattern 描述 string 值的正则匹配约束；Expr 需兼容 Go RE2 与 JS RegExp 公共子集。
type StringPattern struct {
	Expr    string // 正则表达式；为空表示无正则约束
	Message string // 可选；为空时回退至 RulePattern 默认文案
}

// PatternURL 是常用 http/https 地址的正则预设；校验器仅按 Expr 匹配，不感知预设名称。
var PatternURL = StringPattern{
	Expr:    `^[Hh][Tt][Tt][Pp][Ss]?://(\[[^\]]+\]|[^/\s:@?#]+)(:\d+)?([/?#][^\s]*)?$`,
	Message: "取值必须是合法的 http 或 https 地址",
}

// StringConstraintDescriptor 是 string 值的约束；Required/Options/Secret 仅 Single 可用。
type StringConstraintDescriptor struct {
	Required   bool          // 空串非法（仅 Single）
	Pattern    StringPattern // 正则匹配约束；空串跳过，非空由 Required 控制
	ValidRegex bool          // 取值本身须可编译为正则表达式
	Options    []Option      // 非空表示枚举（仅 Single）
	Secret     bool          // 掩码 + 留空不覆盖（仅 Single）
}

var errConstraintMismatch = errors.New("约束与值类型/容器类型不匹配")

// IsSecret 报告该输入框是否为 secret：只认 Single + String + Secret 的合取。
func (d *InputBoxDescriptor) IsSecret() bool {
	return d.Container == ContainerSingle &&
		d.ValueType == ValueString &&
		d.Constraint.StringConstraint != nil &&
		d.Constraint.StringConstraint.Secret
}

func (d *InputBoxDescriptor) IsRequired() bool {
	if d.Container != ContainerSingle {
		return false
	}
	switch d.ValueType {
	case ValueInt:
		return true
	case ValueString:
		c := d.Constraint.StringConstraint
		if c == nil {
			return false
		}
		if c.Required {
			return true
		}
		if len(c.Options) == 0 {
			return false
		}
		for _, o := range c.Options {
			if o.Value == "" {
				return false
			}
		}
		return true
	default:
		return false
	}
}

// validateDescriptor 检查描述符自身是否合法（先于值校验），供注册期自检。
func validateDescriptor(d InputBoxDescriptor) error {
	switch d.ValueType {
	case ValueInt, ValueString:
	default:
		return fmt.Errorf("未知的值类型 '%s'", d.ValueType)
	}
	switch d.Container {
	case ContainerSingle, ContainerDynamicArray:
	default:
		return fmt.Errorf("未知的容器类型 '%s'", d.Container)
	}

	switch d.ValueType {
	case ValueInt:
		if d.Constraint.StringConstraint != nil {
			return errConstraintMismatch
		}
		if err := validateIntConstraint(d.Constraint.IntConstraint); err != nil {
			return err
		}
	case ValueString:
		if d.Constraint.IntConstraint != nil {
			return errConstraintMismatch
		}
		if err := validateStringConstraint(d.Constraint.StringConstraint, d.Container); err != nil {
			return err
		}
	}
	return nil
}

func validateIntConstraint(c *IntConstraintDescriptor) error {
	if c == nil {
		return nil
	}
	if c.Shift < 0 {
		return fmt.Errorf("小数位偏移 Shift 不能为负: %d", c.Shift)
	}
	if c.Min != nil && c.Max != nil {
		if *c.Min > *c.Max {
			return fmt.Errorf("取值下界 %v 大于上界 %v", *c.Min, *c.Max)
		}
		// 端点相等且任一端开区间时区间里一个值也没有，输入框将永远无法通过校验。
		if *c.Min == *c.Max && (c.MinExclusive || c.MaxExclusive) {
			return fmt.Errorf("取值区间为空: 下界与上界同为 %v 且含开区间", *c.Min)
		}
	}
	return nil
}

func validateStringConstraint(c *StringConstraintDescriptor, container ContainerType) error {
	if c == nil {
		return nil
	}
	if c.Pattern.Expr == "" && c.Pattern.Message != "" {
		return errors.New("Pattern 声明了 Message 但 Expr 为空")
	}
	if c.Pattern.Expr != "" {
		if _, err := regexp.Compile(c.Pattern.Expr); err != nil {
			return fmt.Errorf("Pattern 正则非法: %w", err)
		}
	}
	if container != ContainerSingle && (c.Required || len(c.Options) > 0 || c.Secret) {
		return errors.New("Required/Options/Secret 仅 Single 可用")
	}
	if len(c.Options) > 0 && c.Secret {
		return errors.New("枚举约束不能与 Secret 同时使用")
	}
	if len(c.Options) > 1 {
		seen := make(map[string]bool, len(c.Options))
		for _, o := range c.Options {
			if seen[o.Value] {
				return fmt.Errorf("枚举选项值 %q 重复", o.Value)
			}
			seen[o.Value] = true
		}
	}
	return nil
}
