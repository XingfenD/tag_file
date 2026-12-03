package configschema

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// RuleKind 是下发给前端的指令原语集合。
type RuleKind string

const (
	RuleRequired RuleKind = "required"  // 非空
	RuleInt      RuleKind = "int"       // 整数形态（ValueType 内建）
	RuleIntRange RuleKind = "int_range" // 显示单位边界 + Shift 换算
	RuleURL      RuleKind = "url"       // http/https + 主机名
	RuleRegex    RuleKind = "regex"     // 可编译为正则（项级）
	RuleOneOf    RuleKind = "oneof"     // 枚举成员（渲染效果：select）
	RuleSecret   RuleKind = "secret"    // 掩码 + 留空不覆盖（渲染效果：password）
)

// RuleRole 是指令的角色分类：校验或行为。
type RuleRole string

const (
	RoleValidate RuleRole = "validate"
	RoleBehavior RuleRole = "behavior"
)

// Rule 是下发给前端的一条指令，供设置页渲染控件与本地预校验使用。
type Rule struct {
	Kind    RuleKind
	Role    RuleRole
	Params  map[string]string
	Hint    string
	Message string
	Widget  string
}

// RuleSet 是一个输入框分解出的前端指令集合。
type RuleSet struct {
	Rules []Rule
}

type ruleDef struct {
	Role    RuleRole
	Hint    string
	Message string
	Widget  string
}

// ruleDefs 是原语的文案与渲染元数据单源，前端协议与服务端 Validate 共用这些文案模板。
var ruleDefs = map[RuleKind]ruleDef{
	RuleRequired: {Role: RoleValidate, Message: "取值不能为空"},
	RuleInt:      {Role: RoleValidate, Message: "取值必须是整数"},
	RuleIntRange: {Role: RoleValidate, Message: "取值超出合法范围，应为 {{range}}"},
	RuleURL:      {Role: RoleValidate, Message: "取值必须是合法的 http 或 https 地址"},
	RuleRegex:    {Role: RoleValidate, Message: "不是合法的正则表达式"},
	RuleOneOf:    {Role: RoleValidate, Message: "取值必须是以下之一: {{candidates}}", Widget: "select"},
	RuleSecret:   {Role: RoleBehavior, Hint: "已设置，留空不修改", Widget: "password"},
}

// RulesOf 把类型化描述符投影为前端指令集，输出顺序稳定。
func RulesOf(d InputBoxDescriptor) RuleSet {
	switch d.ValueType {
	case ValueInt:
		return RuleSet{Rules: intRulesOf(d.Constraint.IntConstraint)}
	case ValueString:
		return RuleSet{Rules: stringRulesOf(d.Constraint.StringConstraint)}
	default:
		return RuleSet{}
	}
}

func intRulesOf(c *IntConstraintDescriptor) []Rule {
	rules := []Rule{makeRule(RuleInt, nil)}
	if c != nil {
		rules = append(rules, makeRule(RuleIntRange, intRangeParams(c)))
	}
	return rules
}

func stringRulesOf(c *StringConstraintDescriptor) []Rule {
	if c == nil {
		return nil
	}
	var rules []Rule
	if c.Required {
		rules = append(rules, makeRule(RuleRequired, nil))
	}
	switch c.Format {
	case FormatURL:
		rules = append(rules, makeRule(RuleURL, nil))
	case FormatRegex:
		rules = append(rules, makeRule(RuleRegex, nil))
	}
	if c.Secret {
		rules = append(rules, makeRule(RuleSecret, nil))
	}
	if len(c.Options) > 0 {
		rules = append(rules, makeRule(RuleOneOf, oneOfParams(c.Options)))
	}
	return rules
}

func intRangeParams(c *IntConstraintDescriptor) map[string]string {
	params := map[string]string{"shift": strconv.Itoa(c.Shift)}
	if c.Min != nil {
		params["min"] = formatNum(*c.Min)
		if c.MinExclusive {
			params["min_exclusive"] = "true"
		}
	}
	if c.Max != nil {
		params["max"] = formatNum(*c.Max)
		if c.MaxExclusive {
			params["max_exclusive"] = "true"
		}
	}
	return params
}

type optionParam struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

func oneOfParams(options []Option) map[string]string {
	items := make([]optionParam, 0, len(options))
	for _, o := range options {
		items = append(items, optionParam{Value: o.Value, Label: o.Label})
	}
	data, err := json.Marshal(items)
	if err != nil {
		panic(fmt.Sprintf("schema: 枚举选项序列化失败: %v", err))
	}
	return map[string]string{"options": string(data)}
}

func makeRule(kind RuleKind, params map[string]string) Rule {
	def := ruleDefs[kind]
	return Rule{
		Kind:    kind,
		Role:    def.Role,
		Params:  params,
		Hint:    def.Hint,
		Message: renderMessage(def, params),
		Widget:  def.Widget,
	}
}

func renderMessage(def ruleDef, params map[string]string) string {
	msg := def.Message
	if msg == "" {
		return ""
	}
	if strings.Contains(msg, "{{range}}") {
		msg = strings.ReplaceAll(msg, "{{range}}", describeRuleRange(params))
	}
	if strings.Contains(msg, "{{candidates}}") {
		msg = strings.ReplaceAll(msg, "{{candidates}}", joinCandidates(params["options"]))
	}
	for k, v := range params {
		msg = strings.ReplaceAll(msg, "{{"+k+"}}", v)
	}
	return msg
}

func describeRuleRange(p map[string]string) string {
	min, hasMin := p["min"]
	max, hasMax := p["max"]
	return formatRange(min, hasMin, p["min_exclusive"] == "true", max, hasMax, p["max_exclusive"] == "true")
}

func describeIntRange(c *IntConstraintDescriptor) string {
	var minStr, maxStr string
	hasMin := c.Min != nil
	if hasMin {
		minStr = formatNum(*c.Min)
	}
	hasMax := c.Max != nil
	if hasMax {
		maxStr = formatNum(*c.Max)
	}
	return formatRange(minStr, hasMin, c.MinExclusive, maxStr, hasMax, c.MaxExclusive)
}

func formatRange(min string, hasMin, minExclusive bool, max string, hasMax, maxExclusive bool) string {
	left, right := "[", "]"
	if !hasMin || minExclusive {
		left = "("
	}
	if !hasMax || maxExclusive {
		right = ")"
	}
	switch {
	case hasMin && hasMax:
		return left + min + ", " + max + right
	case hasMin:
		return left + min + ", +∞" + right
	case hasMax:
		return "(-∞, " + max + right
	default:
		return "任意值"
	}
}

func joinCandidates(optionsJSON string) string {
	if optionsJSON == "" {
		return ""
	}
	var opts []optionParam
	if err := json.Unmarshal([]byte(optionsJSON), &opts); err != nil {
		return ""
	}
	values := make([]string, 0, len(opts))
	for _, o := range opts {
		values = append(values, o.Value)
	}
	return strings.Join(values, "、")
}

func joinOptionValues(options []Option) string {
	values := make([]string, 0, len(options))
	for _, o := range options {
		values = append(values, o.Value)
	}
	return strings.Join(values, "、")
}

func formatNum(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}
