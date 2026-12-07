package api

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

// /api/search/schema is the builder contract the frontend renders: the
// declared (type, op) pairs must all survive server validation, otherwise the
// UI would offer conditions it cannot submit.
func TestSearchSchemaMatchesValidation(t *testing.T) {
	r, _ := newTestEngine(t)

	code, out := doRequest(t, r, "GET", "/api/search/schema", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	raw, err := json.Marshal(out["types"])
	if err != nil {
		t.Fatalf("marshal types: %v", err)
	}
	var types []struct {
		Type string   `json:"type"`
		Ops  []string `json:"ops"`
	}
	if err := json.Unmarshal(raw, &types); err != nil {
		t.Fatalf("decode types: %v", err)
	}
	if len(types) == 0 {
		t.Fatal("schema 未声明任何条件类型")
	}

	for _, st := range types {
		for _, op := range st.Ops {
			cond := map[string]any{"type": st.Type, "op": op, "value": operandFor(st.Type)}
			if st.Type == "tag_value" {
				cond["tag"] = "tmp"
			}
			query, err := json.Marshal(map[string]any{
				"logic":      "and",
				"conditions": []any{cond},
			})
			if err != nil {
				t.Fatalf("marshal query: %v", err)
			}
			code, out := doRequest(t, r, "POST", "/api/search", "query="+url.QueryEscape(string(query)))
			if msg, _ := out["msg"].(string); code == 400 &&
				(strings.Contains(msg, "不支持") || strings.Contains(msg, "无效的 type")) {
				t.Errorf("schema 声明的 (%s, %s) 被 /api/search 拒绝: %s", st.Type, op, msg)
			}
		}
	}
}

// /api/ai/schema pins the file-level badge domain: a rejected review never
// derives a file status, so it must stay out of ai_statuses.
func TestAISchemaStatusDomains(t *testing.T) {
	r, _ := newTestEngine(t)

	code, out := doRequest(t, r, "GET", "/api/ai/schema", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	toStrings := func(key string) []string {
		raw, err := json.Marshal(out[key])
		if err != nil {
			t.Fatalf("marshal %s: %v", key, err)
		}
		var list []string
		if err := json.Unmarshal(raw, &list); err != nil {
			t.Fatalf("decode %s: %v", key, err)
		}
		return list
	}

	if tasks := toStrings("task_statuses"); len(tasks) != 4 || !contains(tasks, "queued") {
		t.Errorf("task_statuses = %v, want the four task states", tasks)
	}
	if ai := toStrings("ai_statuses"); len(ai) == 0 || contains(ai, "rejected") {
		t.Errorf("ai_statuses = %v, want file-level states without rejected", ai)
	}
	if refine := toStrings("refine_statuses"); len(refine) != 3 || !contains(refine, "done") {
		t.Errorf("refine_statuses = %v, want the three refine states", refine)
	}
}

func contains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

// operandFor keeps the operand valid for each type so only the (type, op)
// whitelist is under test.
func operandFor(typ string) any {
	switch typ {
	case "size":
		return 1
	case "ext":
		return []string{"jpg"}
	case "date":
		return "2026-01-01"
	default:
		return "x"
	}
}
