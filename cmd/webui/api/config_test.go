package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func listOf(m map[string]any, key string) []any {
	if m == nil {
		return nil
	}
	l, _ := m[key].([]any)
	return l
}

func mapOf(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func findBlock(blocks []any, id string) (map[string]any, bool) {
	for _, b := range blocks {
		m := mapOf(b)
		if m["id"] == id {
			return m, true
		}
	}
	return nil, false
}

func findInputBox(boxes []any, key string) (map[string]any, bool) {
	for _, f := range boxes {
		m := mapOf(f)
		if m["key"] == key {
			return m, true
		}
	}
	return nil, false
}

func findRule(rules []any, kind string) (map[string]any, bool) {
	for _, r := range rules {
		m := mapOf(r)
		if m["kind"] == kind {
			return m, true
		}
	}
	return nil, false
}

func failureMap(out map[string]any) map[string]string {
	fails := listOf(out, "failures")
	res := make(map[string]string, len(fails))
	for _, f := range fails {
		m := mapOf(f)
		key, _ := m["key"].(string)
		msg, _ := m["msg"].(string)
		res[key] = msg
	}
	return res
}

func dbConfigValue(t *testing.T, db *gorm.DB, key string) (string, bool) {
	t.Helper()
	var cfg model.Config
	err := db.Where("config_name = ?", key).First(&cfg).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", false
	}
	if err != nil {
		t.Fatalf("read config %s: %v", key, err)
	}
	return cfg.ConfigValue, true
}

func TestConfigSchemaShapeAndValues(t *testing.T) {
	r, _ := newTestEngine(t)

	code, out := doRequest(t, r, "GET", "/api/config/schema", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("schema: got %d %v, want 200 ok=true", code, out)
	}

	blocks := listOf(out, "blocks")
	scan, ok := findBlock(blocks, "scan")
	if !ok {
		t.Fatalf("schema blocks missing scan: %v", blocks)
	}
	ai, ok := findBlock(blocks, "ai")
	if !ok {
		t.Fatalf("schema blocks missing ai: %v", blocks)
	}

	// scan Order(1) 必须在 ai(2) 之前。
	scanIdx, aiIdx := -1, -1
	for i, b := range blocks {
		switch mapOf(b)["id"] {
		case "scan":
			scanIdx = i
		case "ai":
			aiIdx = i
		}
	}
	if scanIdx < 0 || aiIdx < 0 || scanIdx >= aiIdx {
		t.Fatalf("blocks out of order: scan@%d ai@%d (%v)", scanIdx, aiIdx, blocks)
	}
	if scan["title"] == "" || ai["title"] == "" {
		t.Fatalf("blocks missing title: scan=%v ai=%v", scan, ai)
	}

	boxes := listOf(ai, "input_boxes")
	// 键集合由 ai 包的注册表不变量测试负责；这里只守 API 信封本身：
	// 每个键都非空且不重复，否则前端的分槽布局会错位。
	if len(boxes) == 0 {
		t.Fatal("ai block has no input_boxes")
	}
	seen := make(map[string]bool, len(boxes))
	for i, b := range boxes {
		key, _ := mapOf(b)["key"].(string)
		if key == "" {
			t.Fatalf("ai input box[%d] has empty key: %v", i, b)
		}
		if seen[key] {
			t.Fatalf("ai input box key %q appears more than once", key)
		}
		seen[key] = true
	}

	// required reflects whether empty fails validation (spot-check each shape;
	// the full key list lives in internal/service/ai/config_test.go).
	for key, wantReq := range map[string]bool{
		"ai_provider":       true,
		"ollama_url":        true,
		"ai_frame_interval": true,
		"ollama_model":      false,
		"ai_openai_api_key": false,
	} {
		f, ok := findInputBox(boxes, key)
		if !ok {
			t.Fatalf("ai block missing input box %s", key)
		}
		if f["required"] != wantReq {
			t.Fatalf("%s required = %v, want %v", key, f["required"], wantReq)
		}
	}

	// 未种子时 ollama_url 取 default。
	url, ok := findInputBox(boxes, "ollama_url")
	if !ok {
		t.Fatal("ai block missing ollama_url")
	}
	if url["value"] != "http://127.0.0.1:11434" {
		t.Fatalf("ollama_url value = %v, want default", url["value"])
	}

	// 无参数规则（required）的 params 必须是 {} 而非 null。
	reqRule, ok := findRule(listOf(url, "rules"), "required")
	if !ok {
		t.Fatalf("ollama_url rules missing required: %v", url["rules"])
	}
	reqParams := mapOf(reqRule["params"])
	if reqParams == nil || len(reqParams) != 0 {
		t.Fatalf("required rule params = %#v, want empty object {}", reqRule["params"])
	}

	// 格式约束以通用 pattern 规则下发，params.pattern 携带正则字符串。
	patRule, ok := findRule(listOf(url, "rules"), "pattern")
	if !ok {
		t.Fatalf("ollama_url rules missing pattern: %v", url["rules"])
	}
	patParams := mapOf(patRule["params"])
	if pat, _ := patParams["pattern"].(string); pat == "" {
		t.Fatalf("pattern rule params = %#v, want non-empty pattern", patRule["params"])
	}
	if msg, _ := patRule["message"].(string); msg == "" {
		t.Fatalf("pattern rule message is empty: %v", patRule)
	}

	// int_range 规则携带定点偏移与显示单位边界：shift=1、min_exclusive=true。
	interval, ok := findInputBox(boxes, "ai_frame_interval")
	if !ok {
		t.Fatal("ai block missing ai_frame_interval")
	}
	rangeRule, ok := findRule(listOf(interval, "rules"), "int_range")
	if !ok {
		t.Fatalf("ai_frame_interval rules missing int_range: %v", interval["rules"])
	}
	params := mapOf(rangeRule["params"])
	if params["min_exclusive"] != "true" {
		t.Fatalf("int_range min_exclusive = %v, want true", params["min_exclusive"])
	}
	if params["shift"] != "1" {
		t.Fatalf("int_range shift = %v, want 1", params["shift"])
	}
}

func TestConfigSchemaMarksInvalidStored(t *testing.T) {
	r, db := newTestEngine(t)

	// 绕过服务校验，直接落一条非法存量值。
	if err := db.Create(&model.Config{
		ConfigName:  "ollama_url",
		ConfigValue: "no-scheme",
	}).Error; err != nil {
		t.Fatalf("write invalid ollama_url: %v", err)
	}

	_, out := doRequest(t, r, "GET", "/api/config/schema", "")
	ai, ok := findBlock(listOf(out, "blocks"), "ai")
	if !ok {
		t.Fatalf("missing ai block: %v", out)
	}
	url, ok := findInputBox(listOf(ai, "input_boxes"), "ollama_url")
	if !ok {
		t.Fatal("missing ollama_url input box")
	}
	if url["invalid"] != true {
		t.Fatalf("ollama_url invalid = %v, want true", url["invalid"])
	}
	if url["invalid_reason"] == "" || url["invalid_reason"] == nil {
		t.Fatalf("ollama_url invalid_reason empty: %v", url)
	}
	if url["value"] != "no-scheme" {
		t.Fatalf("ollama_url value = %v, want no-scheme", url["value"])
	}
}

func TestSetGroupRejectsRE2InvalidRegex(t *testing.T) {
	r, _ := newTestEngine(t)

	// JS 合法、Go RE2 非法的前瞻断言。
	body := `group=scan&scan_exclude=["(?=a)"]`
	code, out := doRequest(t, r, "POST", "/api/config/group", body)
	if code != 400 || out["ok"] != false {
		t.Fatalf("invalid regex group save: got %d %v, want 400 ok=false", code, out)
	}
	fails := failureMap(out)
	if _, ok := fails["scan_exclude"]; !ok {
		t.Fatalf("failures missing scan_exclude: %v", fails)
	}
}

// doMultipartRequest posts real multipart fields, where net/http keeps values in
// Request.MultipartForm.Value instead of Request.PostForm.
func doMultipartRequest(t *testing.T, r *gin.Engine, method, target string, fields map[string]string) (int, map[string]any) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatalf("write field %s: %v", k, err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req := httptest.NewRequest(method, target, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s %s: %v (body=%s)", method, target, err, w.Body.String())
	}
	return w.Code, out
}

func TestSetGroupAcceptsMultipartForm(t *testing.T) {
	r, db := newTestEngine(t)

	code, out := doMultipartRequest(t, r, http.MethodPost, "/api/config/group", map[string]string{
		"group":        "scan",
		"scan_exclude": `["^tmp"]`,
	})
	if code != http.StatusOK || out["ok"] != true {
		t.Fatalf("multipart group save: got %d %v, want 200 ok=true", code, out)
	}
	if got, ok := dbConfigValue(t, db, "scan_exclude"); !ok || got != `["^tmp"]` {
		t.Fatalf("scan_exclude = %q (found=%v), want [\"^tmp\"]", got, ok)
	}
}

func TestSetConfigGroupUnknownGroupIsBadRequest(t *testing.T) {
	r, _ := newTestEngine(t)
	code, out := doRequest(t, r, "POST", "/api/config/group", "group=no_such_group")
	if code != 400 {
		t.Fatalf("unknown group status = %d, want 400 (body %v)", code, out)
	}
	msg, _ := out["msg"].(string)
	if msg == "" {
		t.Fatalf("msg 为空, want 拒绝原因")
	}
}
