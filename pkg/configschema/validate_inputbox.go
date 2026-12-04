package configschema

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Validate 按强类型描述符直接校验存储形态的取值，不经过规则序列化往返。
// 项级失败拼「第 %d 项%s」（下标从 1）；不含键名，由调用方包装。
func Validate(d InputBoxDescriptor, value string) error {
	if err := validateDescriptor(d); err != nil {
		return err
	}
	if d.Container == ContainerSingle {
		return validateValue(d, value)
	}

	items, err := parseStringArray(value)
	if err != nil {
		return err
	}
	for i, item := range items {
		if err := validateValue(d, item); err != nil {
			return fmt.Errorf("第 %d 项%s", i+1, err)
		}
	}
	return nil
}

func validateValue(d InputBoxDescriptor, value string) error {
	switch d.ValueType {
	case ValueInt:
		return validateIntValue(d.Constraint.IntConstraint, value)
	case ValueString:
		return validateStringValue(d.Constraint.StringConstraint, value)
	default:
		return fmt.Errorf("未知的值类型 '%s'", d.ValueType)
	}
}

func validateIntValue(c *IntConstraintDescriptor, value string) error {
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return errors.New(ruleDefs[RuleInt].Message)
	}
	if c == nil {
		return nil
	}
	display := float64(n) / math.Pow(10, float64(c.Shift))
	if c.Min != nil {
		if c.MinExclusive {
			if display <= *c.Min {
				return intRangeError(c)
			}
		} else if display < *c.Min {
			return intRangeError(c)
		}
	}
	if c.Max != nil {
		if c.MaxExclusive {
			if display >= *c.Max {
				return intRangeError(c)
			}
		} else if display > *c.Max {
			return intRangeError(c)
		}
	}
	return nil
}

func intRangeError(c *IntConstraintDescriptor) error {
	return errors.New(strings.ReplaceAll(ruleDefs[RuleIntRange].Message, "{{range}}", describeIntRange(c)))
}

func validateStringValue(c *StringConstraintDescriptor, value string) error {
	if c == nil {
		return nil
	}
	if c.Required && value == "" {
		return errors.New(ruleDefs[RuleRequired].Message)
	}
	switch c.Format {
	case FormatURL:
		if err := validateURL(value); err != nil {
			return err
		}
	case FormatRegex:
		if _, err := regexp.Compile(value); err != nil {
			return errors.New(ruleDefs[RuleRegex].Message)
		}
	}
	if len(c.Options) > 0 {
		for _, o := range c.Options {
			if o.Value == value {
				return nil
			}
		}
		return errors.New(strings.ReplaceAll(ruleDefs[RuleOneOf].Message, "{{candidates}}", joinOptionValues(c.Options)))
	}
	return nil
}

func validateURL(v string) error {
	if v == "" {
		return errors.New("取值必须是 http 或 https 地址，不能为空")
	}
	u, err := url.Parse(v)
	if err != nil {
		return errors.New(ruleDefs[RuleURL].Message)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("取值必须以 http:// 或 https:// 开头")
	}
	// Host keeps the port, so "http://:8080" passes a Host check; only
	// Hostname tells an empty host apart.
	if u.Hostname() == "" {
		return errors.New("取值必须包含主机名")
	}
	return nil
}

// parseStringArray 解析 JSON 字符串数组并拒绝 JSON null，避免静默清空列表配置。
func parseStringArray(value string) ([]string, error) {
	var items []string
	if err := json.Unmarshal([]byte(value), &items); err != nil || items == nil {
		return nil, errors.New(`取值必须是 JSON 字符串数组，例如 ["a","b"]`)
	}
	return items, nil
}
