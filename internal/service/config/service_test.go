package config_test

import (
	"errors"
	"maps"
	"reflect"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	repoConfig "github.com/XingfenD/tag_file/internal/repository/config"
	aiSvc "github.com/XingfenD/tag_file/internal/service/ai"
	configSvc "github.com/XingfenD/tag_file/internal/service/config"
	fileSvc "github.com/XingfenD/tag_file/internal/service/file"
	"github.com/XingfenD/tag_file/internal/service/serr"
	"github.com/XingfenD/tag_file/internal/testdb"
	"github.com/XingfenD/tag_file/pkg/configschema"
	"gorm.io/gorm"
)

func testRegistry(extra ...configschema.ConfigBlockDescriptor) *configschema.Registry {
	blocks := []configschema.ConfigBlockDescriptor{fileSvc.ConfigBlock(), aiSvc.ConfigBlock()}
	return configschema.NewRegistry(append(blocks, extra...)...)
}

func newTestService(t *testing.T) (*configSvc.Service, *gorm.DB) {
	t.Helper()
	return newTestServiceWith(t)
}

func newTestServiceWith(t *testing.T, extra ...configschema.ConfigBlockDescriptor) (*configSvc.Service, *gorm.DB) {
	t.Helper()
	db := testdb.New(t)
	return configSvc.NewService(repoConfig.NewRepository(db), testRegistry(extra...)), db
}

func rowExists(t *testing.T, db *gorm.DB, key string) bool {
	t.Helper()
	var count int64
	if err := db.Model(&model.Config{}).Where("config_name = ?", key).Count(&count).Error; err != nil {
		t.Fatalf("count %s: %v", key, err)
	}
	return count > 0
}

func rowValue(t *testing.T, db *gorm.DB, key string) string {
	t.Helper()
	var cfg model.Config
	if err := db.Where("config_name = ?", key).First(&cfg).Error; err != nil {
		t.Fatalf("read %s: %v", key, err)
	}
	return cfg.ConfigValue
}

func TestSetValidatesKnownKey(t *testing.T) {
	svc, db := newTestService(t)

	err := svc.Set("ai_max_frames", "201")
	if err == nil {
		t.Fatalf("Set(ai_max_frames, 201) 应返回错误")
	}
	if !strings.Contains(err.Error(), "ai_max_frames") {
		t.Fatalf("错误应包含键名，实际为 %q", err.Error())
	}
	if rowExists(t, db, "ai_max_frames") {
		t.Fatalf("非法值不应写入库")
	}

	if err := svc.Set("ai_max_frames", "200"); err != nil {
		t.Fatalf("Set(ai_max_frames, 200) 应通过: %v", err)
	}
	if err := svc.Set("ai_frame_interval", "0"); err == nil {
		t.Fatalf("Set(ai_frame_interval, 0) 应返回错误")
	}
	// 定点数传输一律整数：非整数 wire（"0.05"）必须被服务端拒绝。
	if err := svc.Set("ai_frame_interval", "0.05"); err == nil {
		t.Fatalf("Set(ai_frame_interval, 0.05) 非整数 wire 应返回错误")
	}
	if err := svc.Set("ai_frame_interval", "1"); err != nil {
		t.Fatalf("Set(ai_frame_interval, 1) 应通过: %v", err)
	}
	if err := svc.Set("ollama_url", "no-scheme"); err == nil {
		t.Fatalf("Set(ollama_url, no-scheme) 应返回错误")
	}
	// 空模型名是「未配置」的合法取值。
	if err := svc.Set("ollama_model", ""); err != nil {
		t.Fatalf("Set(ollama_model, \"\") 应通过: %v", err)
	}
}

func TestSetUnknownKeyPassthrough(t *testing.T) {
	svc, _ := newTestService(t)

	if err := svc.Set("my_custom_key", "任意值"); err != nil {
		t.Fatalf("未知键应原样放行: %v", err)
	}
	if err := svc.Set("", "x"); err == nil {
		t.Fatalf("空键应返回错误")
	}
}

func TestUpdateValidatesKnownKey(t *testing.T) {
	svc, db := newTestService(t)

	if err := svc.Set("ai_max_frames", "10"); err != nil {
		t.Fatalf("seed ai_max_frames: %v", err)
	}
	if err := svc.Update("ai_max_frames", "abc"); err == nil {
		t.Fatalf("Update(ai_max_frames, abc) 应返回错误")
	}
	if got := rowValue(t, db, "ai_max_frames"); got != "10" {
		t.Fatalf("非法 Update 后库值应仍为 10，实际为 %q", got)
	}
}

func TestDeleteGuardsKnownKey(t *testing.T) {
	svc, db := newTestService(t)

	if err := svc.Set("ollama_url", "http://127.0.0.1:11434"); err != nil {
		t.Fatalf("seed ollama_url: %v", err)
	}
	err := svc.Delete("ollama_url")
	if err == nil {
		t.Fatalf("Delete(ollama_url) 应返回错误")
	}
	if !strings.Contains(err.Error(), "恢复默认") {
		t.Fatalf("错误应提示使用恢复默认，实际为 %q", err.Error())
	}
	if !rowExists(t, db, "ollama_url") {
		t.Fatalf("被禁删的已知键行应仍在库中")
	}

	if err := svc.Set("my_custom_key", "v"); err != nil {
		t.Fatalf("seed my_custom_key: %v", err)
	}
	if err := svc.Delete("my_custom_key"); err != nil {
		t.Fatalf("Delete(my_custom_key) 应通过: %v", err)
	}
	if rowExists(t, db, "my_custom_key") {
		t.Fatalf("未知键删除后行应消失")
	}
}

func aiGroupLegal() map[string]string {
	return map[string]string{
		"ai_provider":                 "ollama",
		"ollama_url":                  "http://127.0.0.1:11434",
		"ollama_model":                "llava",
		"ai_openai_url":               "https://api.openai.com/v1",
		"ai_openai_model":             "gpt-4o-mini",
		"ai_openai_api_key":           "sk-test",
		"ai_anthropic_url":            "https://api.anthropic.com",
		"ai_anthropic_model":          "claude-sonnet-4",
		"ai_anthropic_api_key":        "sk-ant-test",
		"ai_refine_provider":          "off",
		"ai_refine_ollama_url":        "http://127.0.0.1:11434",
		"ai_refine_ollama_model":      "llava",
		"ai_refine_openai_url":        "https://api.openai.com/v1",
		"ai_refine_openai_model":      "gpt-4o-mini",
		"ai_refine_openai_api_key":    "sk-refine-test",
		"ai_refine_anthropic_url":     "https://api.anthropic.com",
		"ai_refine_anthropic_model":   "claude-sonnet-4",
		"ai_refine_anthropic_api_key": "sk-ant-refine-test",
		"ai_frame_interval":           "1",
		"ai_frame_diff_threshold":     "10",
		"ai_max_frames":               "10",
	}
}

func TestSetGroupStrictAllOrNothing(t *testing.T) {
	svc, db := newTestService(t)

	if err := svc.SetGroup("ai", aiGroupLegal()); err != nil {
		t.Fatalf("首次 SetGroup(ai) 应通过: %v", err)
	}

	bad := aiGroupLegal()
	bad["ai_max_frames"] = "201"
	bad["ollama_url"] = "http://127.0.0.1:9999"
	bad["ollama_model"] = "other"
	bad["ai_frame_interval"] = "2"
	bad["ai_frame_diff_threshold"] = "20"

	err := svc.SetGroup("ai", bad)
	if err == nil {
		t.Fatalf("含非法值的 SetGroup 应返回错误")
	}
	var verrs configSvc.ValidationErrors
	if !errors.As(err, &verrs) {
		t.Fatalf("错误应为 ValidationErrors，实际为 %T: %v", err, err)
	}
	if _, ok := verrs["ai_max_frames"]; !ok {
		t.Fatalf("ValidationErrors 应含 ai_max_frames，实际为 %v", verrs)
	}
	if got := rowValue(t, db, "ollama_url"); got != "http://127.0.0.1:11434" {
		t.Fatalf("整组失败后 ollama_url 应保持首次值，实际为 %q", got)
	}
	if got := rowValue(t, db, "ai_frame_interval"); got != "1" {
		t.Fatalf("整组失败后 ai_frame_interval 应保持首次值，实际为 %q", got)
	}
}

// TestSetGroupLeavesCallerMapUntouched pins that a failed save is a no-op for
// the caller too: SetGroup drops secret placeholders before validating, and
// that must happen on its own copy, not on the map the HTTP layer handed in.
func TestSetGroupLeavesCallerMapUntouched(t *testing.T) {
	svc, _ := newTestService(t)

	values := aiGroupLegal()
	values["ai_openai_api_key"] = ""
	values["ai_max_frames"] = "201"
	before := maps.Clone(values)

	if err := svc.SetGroup("ai", values); err == nil {
		t.Fatalf("含非法值的 SetGroup 应返回错误")
	}
	if !reflect.DeepEqual(values, before) {
		t.Errorf("失败后调用方 map 被改动:\n got  %v\n want %v", values, before)
	}
}

func TestSetGroupMissingAndForeignKeys(t *testing.T) {
	svc, _ := newTestService(t)

	missing := aiGroupLegal()
	delete(missing, "ai_max_frames")
	err := svc.SetGroup("ai", missing)
	var verrs configSvc.ValidationErrors
	if !errors.As(err, &verrs) {
		t.Fatalf("缺字段应返回 ValidationErrors，实际为 %T: %v", err, err)
	}
	if verrs["ai_max_frames"] != "缺少字段" {
		t.Fatalf("ai_max_frames 应为「缺少字段」，实际为 %q", verrs["ai_max_frames"])
	}

	foreign := aiGroupLegal()
	foreign["scan_exclude"] = "[]"
	err = svc.SetGroup("ai", foreign)
	if !errors.As(err, &verrs) {
		t.Fatalf("多余键应返回 ValidationErrors，实际为 %T: %v", err, err)
	}
	if verrs["scan_exclude"] != "不属于该分组" {
		t.Fatalf("scan_exclude 应为「不属于该分组」，实际为 %q", verrs["scan_exclude"])
	}

	err = svc.SetGroup("no_such_group", aiGroupLegal())
	if err == nil {
		t.Fatalf("未知分组应返回错误")
	}
	if errors.As(err, &verrs) {
		t.Fatalf("未知分组应为普通错误，不应是 ValidationErrors")
	}
	if !strings.Contains(err.Error(), "no_such_group") {
		t.Fatalf("错误应包含分组名，实际为 %q", err.Error())
	}
}

func secretFixture() configschema.ConfigBlockDescriptor {
	return configschema.ConfigBlockDescriptor{
		ID:    "testsecret_group",
		Title: "测试密钥",
		Order: 99,
		InputBoxDescriptorList: []*configschema.InputBoxDescriptor{
			{
				Key:         "testsecret_key",
				Label:       "测试密钥",
				Description: "测试",
				ValueType:   configschema.ValueString,
				Container:   configschema.ContainerSingle,
				Default:     "",
				Constraint: configschema.InputBoxConstraintDescriptor{
					StringConstraint: &configschema.StringConstraintDescriptor{Secret: true},
				},
			},
			{
				Key:         "testsecret_label",
				Label:       "测试标签",
				Description: "测试",
				ValueType:   configschema.ValueString,
				Container:   configschema.ContainerSingle,
				Default:     "",
			},
		},
	}
}

func TestSetGroupSkipsUntouchedSecret(t *testing.T) {
	svc, db := newTestServiceWith(t, secretFixture())

	// 直接写库、绕过 service，避免校验路径干扰种子数据。
	if err := db.Create(&model.Config{ConfigName: "testsecret_key", ConfigValue: "sk-1"}).Error; err != nil {
		t.Fatalf("seed testsecret_key: %v", err)
	}

	// 只提交非 secret 字段：应通过，secret 保持原值，label 写入。
	if err := svc.SetGroup("testsecret_group", map[string]string{"testsecret_label": "v"}); err != nil {
		t.Fatalf("只提交 label 的 SetGroup 应返回 nil: %v", err)
	}
	if got := rowValue(t, db, "testsecret_key"); got != "sk-1" {
		t.Fatalf("未提交的密钥应保持原值 sk-1，实际为 %q", got)
	}
	if got := rowValue(t, db, "testsecret_label"); got != "v" {
		t.Fatalf("label 应写入 v，实际为 %q", got)
	}

	// 显式提交空串的 secret 同样视为「保持不变」：密钥按协议
	// 从不回传，客户端只能交回空占位，空串绝不能抹掉已存密钥。
	if err := svc.SetGroup("testsecret_group", map[string]string{"testsecret_key": "", "testsecret_label": "v"}); err != nil {
		t.Fatalf("提交空串密钥的 SetGroup 应返回 nil: %v", err)
	}
	if got := rowValue(t, db, "testsecret_key"); got != "sk-1" {
		t.Fatalf("空串提交的密钥应保持原值 sk-1，实际为 %q", got)
	}
	if got := rowValue(t, db, "testsecret_label"); got != "v" {
		t.Fatalf("label 应仍为 v，实际为 %q", got)
	}

	// 对照组：只提交 secret、省略非 secret 字段，应报「缺少字段」。
	err := svc.SetGroup("testsecret_group", map[string]string{"testsecret_key": "sk-2"})
	var verrs configSvc.ValidationErrors
	if !errors.As(err, &verrs) {
		t.Fatalf("省略非 secret 字段应返回 ValidationErrors，实际为 %T: %v", err, err)
	}
	if verrs["testsecret_label"] != "缺少字段" {
		t.Fatalf("testsecret_label 应为「缺少字段」，实际为 %q", verrs["testsecret_label"])
	}
}

func TestSetGroupAcceptsEmptyModel(t *testing.T) {
	svc, _ := newTestService(t)

	values := aiGroupLegal()
	values["ollama_model"] = ""
	if err := svc.SetGroup("ai", values); err != nil {
		t.Fatalf("空模型名应通过: %v", err)
	}
}

func TestSchemaView_MasksSecretsAndReportsRequired(t *testing.T) {
	svc, db := newTestServiceWith(t, secretFixture())
	if err := db.Create(&model.Config{ConfigName: "testsecret_key", ConfigValue: "sk-1"}).Error; err != nil {
		t.Fatalf("seed secret: %v", err)
	}

	blocks, err := svc.SchemaView()
	if err != nil {
		t.Fatalf("SchemaView: %v", err)
	}

	var secret, provider *configSvc.SchemaInputBoxView
	for i := range blocks {
		for j := range blocks[i].InputBoxes {
			box := &blocks[i].InputBoxes[j]
			switch box.Key {
			case "testsecret_key":
				secret = box
			case "ai_provider":
				provider = box
			}
		}
	}
	if secret == nil || provider == nil {
		t.Fatalf("SchemaView missing testsecret_key or ai_provider")
	}

	if secret.Value != "" || secret.Default != "" {
		t.Fatalf("secret value/default leaked: value=%q default=%q", secret.Value, secret.Default)
	}
	if !secret.HasValue {
		t.Fatal("secret has_value = false, want true for a stored key")
	}
	if !provider.Required {
		t.Fatal("ai_provider required = false, want true")
	}
}

func TestFindReturnsNilForMissingKeyAndGetStillReportsIt(t *testing.T) {
	svc, _ := newTestService(t)

	cfg, err := svc.Find("no_such_key")
	if err != nil || cfg != nil {
		t.Fatalf("Find(missing) = (%v, %v), want (nil, nil)", cfg, err)
	}
	if _, err := svc.Get("no_such_key"); err == nil {
		t.Fatal("Get(missing) = nil error, want not-found")
	}

	if err := svc.Set("ai_max_frames", "10"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	cfg, err = svc.Find("ai_max_frames")
	if err != nil || cfg == nil || cfg.ConfigValue != "10" {
		t.Fatalf("Find(ai_max_frames) = (%v, %v), want value 10", cfg, err)
	}
}

func TestSet_UnknownGroupIsInvalid(t *testing.T) {
	svc, _ := newTestService(t)

	if err := svc.SetGroup("no_such_group", aiGroupLegal()); !errors.Is(err, serr.Invalid) {
		t.Fatalf("SetGroup(no_such_group) = %v, want serr.Invalid", err)
	}
	if err := svc.Set("", "x"); !errors.Is(err, serr.Invalid) {
		t.Fatalf("Set(empty key) = %v, want serr.Invalid", err)
	}
}

func TestGet_MissingConfigIsNotFound(t *testing.T) {
	svc, _ := newTestService(t)

	if _, err := svc.Get("no_such_key"); !errors.Is(err, serr.NotFound) {
		t.Fatalf("Get(no_such_key) = %v, want serr.NotFound", err)
	}
}
