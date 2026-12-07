package search

import (
	"encoding/json"
	"fmt"
	"time"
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
	return validateConditions(q.Conditions)
}

// schemaTable is the single source of legal condition types and ops. Order is
// part of the wire contract for the builder UI (map iteration would shuffle
// it); an op from another type's set would match the wrong clause-builder
// branch, so per-type op sets are validated strictly.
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

// SchemaType is one condition type with its legal ops for UI consumption.
type SchemaType struct {
	Type string   `json:"type"`
	Ops  []string `json:"ops"`
}

// Schema is the search builder schema as an ordered snapshot of schemaTable.
func Schema() []SchemaType {
	out := make([]SchemaType, 0, len(schemaTable))
	for _, e := range schemaTable {
		out = append(out, SchemaType{Type: e.typ, Ops: append([]string(nil), e.ops...)})
	}
	return out
}

func validateConditions(conditions []SearchCondition) error {
	for i, c := range conditions {
		if c.IsGroup() {
			if c.Logic != "and" && c.Logic != "or" {
				return fmt.Errorf("条件组[%d]: logic 必须是 and 或 or", i)
			}
			if len(c.Conditions) == 0 {
				return fmt.Errorf("条件组[%d]: 不能为空", i)
			}
			if err := validateConditions(c.Conditions); err != nil {
				return err
			}
			continue
		}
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
