package search

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/XingfenD/tag_file/internal/constant"
)

// SearchQuery is the top-level structured query.
type SearchQuery struct {
	Logic      string            `json:"logic"` // "and" / "or"
	Conditions []SearchCondition `json:"conditions"`
}

// SearchCondition is either a leaf condition or a nested group.
// It is a group when Logic is set or Conditions is non-nil; otherwise a leaf.
type SearchCondition struct {
	// Leaf fields
	Type  string `json:"type,omitempty"`  // filename, tag, tag_value, size, ext, date
	Op    string `json:"op,omitempty"`    // contains, has, gt, etc.
	Value any    `json:"value,omitempty"` // string, float64, []string
	Tag   string `json:"tag,omitempty"`   // tag_value type only

	// Group fields
	Logic      string            `json:"logic,omitempty"`
	Conditions []SearchCondition `json:"conditions,omitempty"`
}

func (c *SearchCondition) IsGroup() bool {
	return c.Logic != "" || c.Conditions != nil
}

func validateQuery(q *SearchQuery) error {
	if q.Logic != "and" && q.Logic != "or" {
		return fmt.Errorf("logic 必须是 and 或 or")
	}
	if len(q.Conditions) == 0 {
		return fmt.Errorf("至少需要一个条件")
	}
	leaves := 0
	deep := false
	if err := validateConditions(q.Conditions, 0, &leaves, &deep); err != nil {
		return err
	}
	if deep {
		if _, _, err := dnfBudget(q.Logic, q.Conditions); err != nil {
			return err
		}
	}
	return nil
}

// schemaTable is the single source of legal condition types and ops. The
// order is a wire contract: the builder dropdowns render it verbatim.
var schemaTable = []struct {
	typ string
	ops []string
}{
	{"filename", []string{"contains", "not_contains", "equals"}},
	{"tag", []string{"has", "not_has"}},
	{"tag_value", []string{"has", "not_has"}},
	{"size", []string{"gt", "gte", "lt", "lte"}},
	{"ext", []string{"in", "not_in"}},
	{"date", []string{"gt", "gte", "lt", "lte"}},
}

var validOpsByType = func() map[string]map[string]bool {
	m := make(map[string]map[string]bool, len(schemaTable))
	for _, e := range schemaTable {
		ops := make(map[string]bool, len(e.ops))
		for _, op := range e.ops {
			ops[op] = true
		}
		m[e.typ] = ops
	}
	return m
}()

type SchemaType struct {
	Type string   `json:"type"`
	Ops  []string `json:"ops"`
}

func Schema() []SchemaType {
	out := make([]SchemaType, 0, len(schemaTable))
	for _, e := range schemaTable {
		out = append(out, SchemaType{Type: e.typ, Ops: append([]string(nil), e.ops...)})
	}
	return out
}

// validateConditions checks nesting, leaf count and leaf fields for every query.
// deep records whether a group is nested under another group, matching when the
// builder expands history via DNF.
func validateConditions(conditions []SearchCondition, depth int, leaves *int, deep *bool) error {
	for i, c := range conditions {
		if c.IsGroup() {
			if c.Logic != "and" && c.Logic != "or" {
				return fmt.Errorf("条件组[%d]: logic 必须是 and 或 or", i)
			}
			if len(c.Conditions) == 0 {
				return fmt.Errorf("条件组[%d]: 不能为空", i)
			}
			nextDepth := depth + 1
			if nextDepth > constant.SearchMaxDepth {
				return fmt.Errorf("搜索条件嵌套不能超过 %d 层", constant.SearchMaxDepth)
			}
			if nextDepth >= 2 {
				*deep = true
			}
			if err := validateConditions(c.Conditions, nextDepth, leaves, deep); err != nil {
				return err
			}
			continue
		}
		*leaves++
		if *leaves > constant.SearchMaxRows {
			return fmt.Errorf("搜索条件行数不能超过 %d", constant.SearchMaxRows)
		}
		if err := validateLeaf(c, i); err != nil {
			return err
		}
	}
	return nil
}

// dnfBudget bounds DNF expansion for deeply nested trees, mirroring the
// builder's history restore without rejecting shallow CNF queries.
func dnfBudget(logic string, conditions []SearchCondition) (int, int, error) {
	terms, rows := 0, 0
	if logic == "and" {
		terms = 1
	}
	for _, c := range conditions {
		var childTerms, childRows int
		if c.IsGroup() {
			var err error
			childTerms, childRows, err = dnfBudget(c.Logic, c.Conditions)
			if err != nil {
				return 0, 0, err
			}
		} else {
			childTerms, childRows = 1, 1
		}
		if logic == "or" {
			terms += childTerms
			rows += childRows
		} else {
			rows = rows*childTerms + terms*childRows
			terms *= childTerms
		}
		if terms > constant.SearchMaxTerms {
			return 0, 0, fmt.Errorf("搜索条件展开后的项数不能超过 %d", constant.SearchMaxTerms)
		}
		if rows > constant.SearchMaxRows {
			return 0, 0, fmt.Errorf("搜索条件行数不能超过 %d", constant.SearchMaxRows)
		}
	}
	return terms, rows, nil
}

func validateLeaf(c SearchCondition, i int) error {
	ops, known := validOpsByType[c.Type]
	if !known {
		return fmt.Errorf("条件[%d]: 无效的 type '%s'", i, c.Type)
	}
	if !ops[c.Op] {
		return fmt.Errorf("条件[%d]: type '%s' 不支持 op '%s'", i, c.Type, c.Op)
	}
	if c.Value == nil {
		return fmt.Errorf("条件[%d]: value 不能为空", i)
	}
	if c.Type == "tag_value" && c.Tag == "" {
		return fmt.Errorf("条件[%d]: tag_value 类型必须指定 tag 字段", i)
	}
	return nil
}

// toInt64 converts a size operand to int64. Values built in Go may be int or
// int64; values decoded from JSON are float64 or json.Number.
func toInt64(v any) int64 {
	switch n := v.(type) {
	case int:
		return int64(n)
	case int64:
		return n
	case float64:
		return int64(n)
	case json.Number:
		i, _ := n.Int64()
		return i
	default:
		return 0
	}
}

func toStringSlice(v any) []string {
	switch arr := v.(type) {
	case []any:
		result := make([]string, 0, len(arr))
		for _, item := range arr {
			if s, ok := item.(string); ok {
				result = append(result, s)
			}
		}
		return result
	case []string:
		return arr
	default:
		return nil
	}
}

func parseDate(s string) (time.Time, error) {
	layouts := []string{"2006-01-02", "2006-01-02T15:04:05", time.RFC3339}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("无效的日期格式: %s", s)
}
