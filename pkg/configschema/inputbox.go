package configschema

import (
	"errors"
	"fmt"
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

// ConfigBlockDescriptor 是设置页的一个配置块，注册以块为单位。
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

// StringFormat 是 string 值的语法格式约束。
type StringFormat string

const (
	FormatNone  StringFormat = ""
	FormatURL   StringFormat = "url"
	FormatRegex StringFormat = "regex" // 仅 DynamicArray 的项约束可用
)

// StringConstraintDescriptor 是 string 值的约束；Required/Options/Secret 仅 Single 可用。
type StringConstraintDescriptor struct {
	Required bool     // 空串非法（仅 Single）
	Format   StringFormat
	Options  []Option // 非空表示枚举（仅 Single）
	Secret   bool     // 掩码 + 留空不覆盖（仅 Single）
}

var errConstraintMismatch = errors.New("约束与值类型/容器类型不匹配")

// IsSecret 报告该输入框是否为 secret：只认 Single + String + Secret 的合取。
func (d *InputBoxDescriptor) IsSecret() bool {
	return d.Container == ContainerSingle &&
		d.ValueType == ValueString &&
		d.Constraint.StringConstraint != nil &&
		d.Constraint.StringConstraint.Secret
}

// validateDescriptor 检查描述符自身是否合法（先于值校验），供 RegisterBlock 启动期自检。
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
	switch c.Format {
	case FormatNone, FormatURL, FormatRegex:
	default:
		return fmt.Errorf("未知的字符串格式 '%s'", c.Format)
	}
	if c.Format == FormatRegex && container == ContainerSingle {
		return errors.New("regex 格式仅 DynamicArray 的项约束可用")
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
