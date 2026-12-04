package config

import (
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strings"

	"github.com/XingfenD/tag_file/internal/model"
	repoConfig "github.com/XingfenD/tag_file/internal/repository/config"
	"github.com/XingfenD/tag_file/internal/service/serr"
	"github.com/XingfenD/tag_file/pkg/configschema"
)

type Service struct {
	configRepo *repoConfig.Repository
	reg        *configschema.Registry
}

// ValidationErrors 收集整组保存时每个键的校验失败原因，键为配置键，值为原因。
type ValidationErrors map[string]string

func (v ValidationErrors) Error() string {
	keys := make([]string, 0, len(v))
	for k := range v {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s: %s", k, v[k]))
	}
	return strings.Join(parts, "; ")
}

func NewService(configRepo *repoConfig.Repository, reg *configschema.Registry) *Service {
	if reg == nil {
		reg = configschema.NewRegistry()
	}
	return &Service{
		configRepo: configRepo,
		reg:        reg,
	}
}

// GroupTitle returns a block's display title, falling back to its id.
func (s *Service) GroupTitle(group string) string {
	if block := s.reg.BlockOf(group); block != nil {
		return block.Title
	}
	return group
}

func (s *Service) Set(key string, value string) error {
	if key == "" {
		return serr.Invalidf("配置键不能为空")
	}
	if err := s.validateKnown(key, value); err != nil {
		return err
	}
	return s.configRepo.Set(key, value)
}

// SetGroup 整组保存：分组内每个输入框都必须出现且合法，values 中也不允许混入
// 分组外的键。任一问题都返回 ValidationErrors，且一个键都不写入。
// secret 键例外：按协议从不回传值、只回 has_value，客户端从未收到过
// 已存密钥、也就无法把它原样回传，因此缺失或显式空串都视为「保持不变」而非
// 「缺少字段」/「写空」——跳过校验并在写库前把该键从 values 里删掉。
func (s *Service) SetGroup(group string, values map[string]string) error {
	block := s.reg.BlockOf(group)
	if block == nil {
		return serr.Invalidf("未知配置分组 '%s'", group)
	}

	// Work on a copy: validation may fail, and a failed save must leave the
	// caller's map exactly as it was.
	vals := make(map[string]string, len(values))
	for k, v := range values {
		vals[k] = v
	}

	verrs := ValidationErrors{}
	known := make(map[string]struct{}, len(block.InputBoxDescriptorList))
	for _, f := range block.InputBoxDescriptorList {
		known[f.Key] = struct{}{}
		value, ok := vals[f.Key]
		if f.IsSecret() && (!ok || value == "") {
			// 空密钥绝不进 SetMany：显式提交的空串只是客户端占位，不是「清空」指令。
			delete(vals, f.Key)
			continue
		}
		if !ok {
			verrs[f.Key] = "缺少字段"
			continue
		}
		if err := configschema.Validate(*f, value); err != nil {
			verrs[f.Key] = err.Error()
		}
	}
	for key := range vals {
		if _, ok := known[key]; !ok {
			verrs[key] = "不属于该分组"
		}
	}
	if len(verrs) > 0 {
		return verrs
	}
	return s.configRepo.SetMany(vals)
}

// Find returns the config row, or (nil, nil) when the key is absent. Callers
// that treat a missing key as "no setting" use this instead of Get.
func (s *Service) Find(key string) (*model.Config, error) {
	cfg, err := s.configRepo.Get(key)
	if err != nil {
		log.Printf("[config] Find: %v", err)
		return nil, fmt.Errorf("查询配置失败: %w", err)
	}
	return cfg, nil
}

func (s *Service) Get(key string) (*model.Config, error) {
	cfg, err := s.Find(key)
	if err != nil {
		return nil, err
	}
	if cfg == nil {
		return nil, serr.NotFoundf("配置 '%s' 不存在", key)
	}
	return cfg, nil
}

// MigrateDecimalToFixedPoint runs a one-time decimal→fixed-point config
// migration through the repository.
func (s *Service) MigrateDecimalToFixedPoint(migrationID, key string, shift int, legacyApplied bool) error {
	return s.configRepo.MigrateDecimalToFixedPoint(migrationID, key, shift, legacyApplied)
}

func (s *Service) List(offset, limit int) ([]model.Config, int64, error) {
	list, total, err := s.configRepo.List().Offset(offset).Limit(limit).Exec()
	if err != nil {
		log.Printf("[config] List: %v", err)
		return nil, 0, fmt.Errorf("查询配置列表失败: %w", err)
	}
	return list, total, nil
}

func (s *Service) Delete(key string) error {
	if _, ok := s.reg.Lookup(key); ok {
		return fmt.Errorf("配置 '%s' 是系统配置，不能删除；如需还原请使用恢复默认", key)
	}
	cfg, err := s.configRepo.Get(key)
	if err != nil {
		log.Printf("[config] Delete: get: %v", err)
		return fmt.Errorf("查询配置失败: %w", err)
	}
	if cfg == nil {
		return fmt.Errorf("配置 '%s' 不存在", key)
	}
	return s.configRepo.Delete(key)
}

// validateKnown checks a registered key's descriptor; unknown keys are unrestricted.
func (s *Service) validateKnown(key string, value string) error {
	d, ok := s.reg.Lookup(key)
	if !ok {
		return nil
	}
	if err := configschema.Validate(*d, value); err != nil {
		return serr.Invalidf("配置 %s 不合法: %v", key, err)
	}
	return nil
}

func (s *Service) Count() (int64, error) {
	n, err := s.configRepo.Count()
	if err != nil {
		log.Printf("[config] Count: %v", err)
		return 0, fmt.Errorf("统计配置项失败: %w", err)
	}
	return n, nil
}

// SchemaBlockView / SchemaInputBoxView / SchemaRuleView / SchemaConditionView
// are the config page's read model: stored values, validation state and the
// front-end rule projection, with secret values and defaults already masked.
type SchemaBlockView struct {
	ID         string               `json:"id"`
	Title      string               `json:"title"`
	Order      int                  `json:"order"`
	InputBoxes []SchemaInputBoxView `json:"input_boxes"`
}

type SchemaInputBoxView struct {
	Key           string               `json:"key"`
	Label         string               `json:"label"`
	Description   string               `json:"description"`
	ValueType     string               `json:"value_type"`
	Container     string               `json:"container"`
	Required      bool                 `json:"required"`
	Default       string               `json:"default"`
	Unit          string               `json:"unit"`
	ShowIf        *SchemaConditionView `json:"show_if"`
	Rules         []SchemaRuleView     `json:"rules"`
	Value         string               `json:"value"`
	HasValue      bool                 `json:"has_value"`
	Invalid       bool                 `json:"invalid"`
	InvalidReason string               `json:"invalid_reason"`
}

type SchemaRuleView struct {
	Kind    string            `json:"kind"`
	Role    string            `json:"role"`
	Params  map[string]string `json:"params"`
	Hint    string            `json:"hint"`
	Message string            `json:"message"`
	Widget  string            `json:"widget"`
}

type SchemaConditionView struct {
	Key    string `json:"key"`
	Equals string `json:"equals"`
}

func (s *Service) SchemaView() ([]SchemaBlockView, error) {
	cfgs, _, err := s.List(0, 0)
	if err != nil {
		return nil, err
	}
	stored := make(map[string]string, len(cfgs))
	for _, cfg := range cfgs {
		stored[cfg.ConfigName] = cfg.ConfigValue
	}

	blocks := s.reg.Blocks()
	out := make([]SchemaBlockView, 0, len(blocks))
	for _, b := range blocks {
		boxes := make([]SchemaInputBoxView, 0, len(b.InputBoxDescriptorList))
		for _, d := range b.InputBoxDescriptorList {
			boxes = append(boxes, schemaInputBoxView(d, stored))
		}
		out = append(out, SchemaBlockView{
			ID:         b.ID,
			Title:      b.Title,
			Order:      b.Order,
			InputBoxes: boxes,
		})
	}
	return out, nil
}

func schemaInputBoxView(d *configschema.InputBoxDescriptor, stored map[string]string) SchemaInputBoxView {
	value := d.Default
	hasValue := false
	if v, ok := stored[d.Key]; ok {
		value = v
		hasValue = v != ""
	}

	invalid := false
	invalidReason := ""
	if !d.IsSecret() {
		if err := configschema.Validate(*d, value); err != nil {
			invalid = true
			invalidReason = err.Error()
		}
	}

	// A secret's Default can itself be a plaintext key, so it is masked too.
	defaultValue := d.Default
	if d.IsSecret() {
		value = ""
		defaultValue = ""
	}

	var showIf *SchemaConditionView
	if d.ShowIf != nil {
		showIf = &SchemaConditionView{Key: d.ShowIf.Key, Equals: d.ShowIf.Equals}
	}

	rs := configschema.RulesOf(*d)
	return SchemaInputBoxView{
		Key:           d.Key,
		Label:         d.Label,
		Description:   d.Description,
		ValueType:     string(d.ValueType),
		Container:     string(d.Container),
		Required:      ruleSetRequired(d, rs),
		Default:       defaultValue,
		Unit:          d.Unit,
		ShowIf:        showIf,
		Rules:         schemaRuleViews(rs.Rules),
		Value:         value,
		HasValue:      hasValue,
		Invalid:       invalid,
		InvalidReason: invalidReason,
	}
}

// ruleSetRequired judges emptiness from the rule set alone: the empty wire is
// a missing value only when some validate rule rejects it — the non-empty
// rule, the int wire ("" never parses) or an enum without an empty candidate.
// A container legitimately stores "[]" (an empty list is a value), so empty
// is never missing there.
func ruleSetRequired(d *configschema.InputBoxDescriptor, rs configschema.RuleSet) bool {
	if d.Container != configschema.ContainerSingle {
		return false
	}
	for _, r := range rs.Rules {
		switch r.Kind {
		case configschema.RuleRequired, configschema.RuleInt:
			return true
		case configschema.RuleOneOf:
			var opts []struct {
				Value string `json:"value"`
			}
			if err := json.Unmarshal([]byte(r.Params["options"]), &opts); err != nil {
				continue
			}
			emptyAllowed := false
			for _, o := range opts {
				if o.Value == "" {
					emptyAllowed = true
				}
			}
			if !emptyAllowed {
				return true
			}
		}
	}
	return false
}

func schemaRuleViews(rules []configschema.Rule) []SchemaRuleView {
	out := make([]SchemaRuleView, 0, len(rules))
	for _, r := range rules {
		params := r.Params
		if params == nil {
			params = map[string]string{}
		}
		out = append(out, SchemaRuleView{
			Kind:    string(r.Kind),
			Role:    string(r.Role),
			Params:  params,
			Hint:    r.Hint,
			Message: r.Message,
			Widget:  r.Widget,
		})
	}
	return out
}
