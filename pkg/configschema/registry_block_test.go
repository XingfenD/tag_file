package configschema_test

import (
	"sort"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/pkg/configschema"
)

// 测试块 ID 与键用 testblk_ 前缀避免与生产块冲突；断言只看测试键的
// 相对位置，不依赖注册表里的绝对内容。注册只走 NewRegistry，与生产装配同路径。

// mustPanic 断言 fn 触发 panic，返回 panic 文案以便检查。
func mustPanic(t *testing.T, fn func()) (msg string) {
	t.Helper()
	defer func() {
		recovered := recover()
		if recovered == nil {
			t.Fatalf("期望 panic，但没有触发")
		}
		msg = panicMessage(recovered)
	}()
	fn()
	return ""
}

func panicMessage(recovered any) string {
	switch v := recovered.(type) {
	case string:
		return v
	case error:
		return v.Error()
	default:
		return ""
	}
}

func TestNewRegistrySelfCheck(t *testing.T) {
	t.Run("坏描述符", func(t *testing.T) {
		msg := mustPanic(t, func() {
			configschema.NewRegistry(configschema.ConfigBlockDescriptor{
				ID:    "testblk_bad",
				Title: "自检用",
				Order: 900,
				InputBoxDescriptorList: []*configschema.InputBoxDescriptor{{
					Key:       "testblk_bad_key",
					ValueType: configschema.ValueInt,
					Container: configschema.ContainerSingle,
					Constraint: configschema.InputBoxConstraintDescriptor{
						StringConstraint: &configschema.StringConstraintDescriptor{},
					},
				}},
			})
		})
		if !strings.Contains(msg, "testblk_bad_key") {
			t.Fatalf("panic 文案应包含键名，实际为 %q", msg)
		}
	})

	t.Run("默认值非法", func(t *testing.T) {
		msg := mustPanic(t, func() {
			configschema.NewRegistry(configschema.ConfigBlockDescriptor{
				ID:    "testblk_baddefault",
				Title: "默认值自检用",
				Order: 905,
				InputBoxDescriptorList: []*configschema.InputBoxDescriptor{{
					Key:       "testblk_baddefault_key",
					Default:   "10", // 越出 [1, 9]
					ValueType: configschema.ValueInt,
					Container: configschema.ContainerSingle,
					Constraint: configschema.InputBoxConstraintDescriptor{
						IntConstraint: &configschema.IntConstraintDescriptor{Min: configschema.Ptr(1.0), Max: configschema.Ptr(9.0)},
					},
				}},
			})
		})
		if !strings.Contains(msg, "testblk_baddefault_key") {
			t.Fatalf("panic 文案应包含键名，实际为 %q", msg)
		}
	})

	t.Run("重复块", func(t *testing.T) {
		block := configschema.ConfigBlockDescriptor{
			ID:    "testblk_dupblk",
			Title: "重复块用",
			Order: 901,
			InputBoxDescriptorList: []*configschema.InputBoxDescriptor{{
				Key:       "testblk_dupblk_key",
				ValueType: configschema.ValueString,
				Container: configschema.ContainerSingle,
			}},
		}
		msg := mustPanic(t, func() {
			configschema.NewRegistry(block, configschema.ConfigBlockDescriptor{
				ID:    "testblk_dupblk",
				Title: "再次注册",
				Order: 902,
			})
		})
		if !strings.Contains(msg, "testblk_dupblk") {
			t.Fatalf("panic 文案应点名重复的块 ID，实际为 %q", msg)
		}
	})

	t.Run("重复键", func(t *testing.T) {
		msg := mustPanic(t, func() {
			configschema.NewRegistry(
				configschema.ConfigBlockDescriptor{
					ID:    "testblk_dupkey_a",
					Title: "重复键用 A",
					Order: 903,
					InputBoxDescriptorList: []*configschema.InputBoxDescriptor{{
						Key:       "testblk_dup_key",
						ValueType: configschema.ValueString,
						Container: configschema.ContainerSingle,
					}},
				},
				configschema.ConfigBlockDescriptor{
					ID:    "testblk_dupkey_b",
					Title: "重复键用 B",
					Order: 904,
					InputBoxDescriptorList: []*configschema.InputBoxDescriptor{{
						Key:       "testblk_dup_key",
						ValueType: configschema.ValueString,
						Container: configschema.ContainerSingle,
					}},
				},
			)
		})
		if !strings.Contains(msg, "testblk_dup_key") {
			t.Fatalf("panic 文案应包含键名，实际为 %q", msg)
		}
	})
}

func TestBlockRegistryOrdering(t *testing.T) {
	// 故意先传 Order 大的块（块间验证真的排序）；块内先写 Key 大的描述符
	// （块内验证保持声明顺序，不按键名重排）。
	beta := &configschema.InputBoxDescriptor{
		Key:       "testblk_beta",
		ValueType: configschema.ValueString,
		Container: configschema.ContainerSingle,
	}
	zeta := &configschema.InputBoxDescriptor{
		Key:       "testblk_zeta",
		Default:   "zeta-default", // Required 声明下默认值必须非空
		ValueType: configschema.ValueString,
		Container: configschema.ContainerSingle,
		Constraint: configschema.InputBoxConstraintDescriptor{
			StringConstraint: &configschema.StringConstraintDescriptor{Required: true},
		},
	}
	alpha := &configschema.InputBoxDescriptor{
		Key:       "testblk_alpha",
		Default:   "5", // 必须落在 [1, 9] 内，注册自检用
		ValueType: configschema.ValueInt,
		Container: configschema.ContainerSingle,
		Constraint: configschema.InputBoxConstraintDescriptor{
			IntConstraint: &configschema.IntConstraintDescriptor{Min: configschema.Ptr(1.0), Max: configschema.Ptr(9.0)},
		},
	}
	testReg := configschema.NewRegistry(
		configschema.ConfigBlockDescriptor{
			ID:                     "testblk_b",
			Title:                  "B 块",
			Order:                  2,
			InputBoxDescriptorList: []*configschema.InputBoxDescriptor{beta},
		},
		configschema.ConfigBlockDescriptor{
			ID:                     "testblk_a",
			Title:                  "A 块",
			Order:                  1,
			InputBoxDescriptorList: []*configschema.InputBoxDescriptor{zeta, alpha},
		},
	)

	t.Run("Blocks 按 Order 升序", func(t *testing.T) {
		blocks := testReg.Blocks()
		posA, posB := -1, -1
		for i, b := range blocks {
			switch b.ID {
			case "testblk_a":
				posA = i
			case "testblk_b":
				posB = i
			}
		}
		if posA < 0 || posB < 0 {
			t.Fatalf("Blocks() 缺少测试块，实际为 %+v", blocks)
		}
		if posA > posB {
			t.Fatalf("Blocks() 未按 Order 升序：testblk_a 在 %d，testblk_b 在 %d", posA, posB)
		}
	})

	t.Run("Blocks 同 Order 按 ID 升序", func(t *testing.T) {
		// 故意先传 ID 大的块，验证同 Order 时真的按 ID 决胜。
		tieReg := configschema.NewRegistry(
			configschema.ConfigBlockDescriptor{
				ID:    "testblk_tie_b",
				Title: "同序 B",
				Order: 500,
				InputBoxDescriptorList: []*configschema.InputBoxDescriptor{{
					Key:       "testblk_tie_b_key",
					ValueType: configschema.ValueString,
					Container: configschema.ContainerSingle,
				}},
			},
			configschema.ConfigBlockDescriptor{
				ID:    "testblk_tie_a",
				Title: "同序 A",
				Order: 500,
				InputBoxDescriptorList: []*configschema.InputBoxDescriptor{{
					Key:       "testblk_tie_a_key",
					ValueType: configschema.ValueString,
					Container: configschema.ContainerSingle,
				}},
			},
		)
		blocks := tieReg.Blocks()
		posA, posB := -1, -1
		for i, b := range blocks {
			switch b.ID {
			case "testblk_tie_a":
				posA = i
			case "testblk_tie_b":
				posB = i
			}
		}
		if posA < 0 || posB < 0 {
			t.Fatalf("Blocks() 缺少同序测试块，实际为 %+v", blocks)
		}
		if posA > posB {
			t.Fatalf("Blocks() 同 Order 应按 ID 升序：testblk_tie_a 在 %d，testblk_tie_b 在 %d", posA, posB)
		}
	})

	t.Run("BlockOf 块内保持声明顺序", func(t *testing.T) {
		blk := testReg.BlockOf("testblk_a")
		if blk == nil {
			t.Fatalf("BlockOf(\"testblk_a\") 不应返回 nil")
		}
		if len(blk.InputBoxDescriptorList) != 2 {
			t.Fatalf("BlockOf(\"testblk_a\") 应返回 2 个描述符，实际为 %d 个", len(blk.InputBoxDescriptorList))
		}
		// 声明顺序即设置页布局顺序：zeta 先于 alpha 声明，读取端不得按键名重排。
		if blk.InputBoxDescriptorList[0].Key != "testblk_zeta" || blk.InputBoxDescriptorList[1].Key != "testblk_alpha" {
			t.Fatalf("BlockOf 块内描述符未保持声明顺序：%v", keysOfBoxes(blk.InputBoxDescriptorList))
		}
	})

	t.Run("BlockOf 未知块返回 nil", func(t *testing.T) {
		if blk := testReg.BlockOf("testblk_absent"); blk != nil {
			t.Fatalf("BlockOf(\"testblk_absent\") 应返回 nil，实际为 %+v", blk)
		}
	})

	t.Run("All 跨块按 Key 升序", func(t *testing.T) {
		boxes := testReg.All()
		if len(boxes) < 3 {
			t.Fatalf("All() 至少应包含 3 个测试描述符，实际为 %d 个", len(boxes))
		}
		keys := keysOfBoxes(boxes)
		if !sort.SliceIsSorted(keys, func(i, j int) bool { return keys[i] < keys[j] }) {
			t.Fatalf("All() 未按 Key 升序：%v", keys)
		}
		posAlpha, posBeta, posZeta := -1, -1, -1
		for i, k := range keys {
			switch k {
			case "testblk_alpha":
				posAlpha = i
			case "testblk_beta":
				posBeta = i
			case "testblk_zeta":
				posZeta = i
			}
		}
		if posAlpha < 0 || posBeta < 0 || posZeta < 0 {
			t.Fatalf("All() 缺少测试键：%v", keys)
		}
		if !(posAlpha < posBeta && posBeta < posZeta) {
			t.Fatalf("All() 测试键相对顺序错误：%v", keys)
		}
	})

	t.Run("Lookup", func(t *testing.T) {
		got, ok := testReg.Lookup("testblk_zeta")
		if !ok {
			t.Fatalf("Lookup(\"testblk_zeta\") 应命中")
		}
		if got.Key != zeta.Key || got.ValueType != zeta.ValueType || got.Container != zeta.Container {
			t.Fatalf("Lookup 返回的描述符与注册时不一致：%+v", got)
		}
		if got.Constraint.StringConstraint == nil || !got.Constraint.StringConstraint.Required {
			t.Fatalf("Lookup 返回的约束与注册时不一致：%+v", got.Constraint.StringConstraint)
		}
		if _, ok := testReg.Lookup("no_such_key"); ok {
			t.Fatalf("Lookup(\"no_such_key\") 不应命中")
		}
	})
}

func keysOfBoxes(boxes []*configschema.InputBoxDescriptor) []string {
	keys := make([]string, 0, len(boxes))
	for _, d := range boxes {
		keys = append(keys, d.Key)
	}
	return keys
}

func TestRegistry_IsolatedInstances(t *testing.T) {
	a := configschema.NewRegistry(configschema.ConfigBlockDescriptor{
		ID:    "iso_a",
		Title: "A",
		Order: 1,
		InputBoxDescriptorList: []*configschema.InputBoxDescriptor{{
			Key:       "iso_a_key",
			ValueType: configschema.ValueString,
			Container: configschema.ContainerSingle,
		}},
	})
	b := configschema.NewRegistry(configschema.ConfigBlockDescriptor{
		ID:    "iso_b",
		Title: "B",
		Order: 2,
		InputBoxDescriptorList: []*configschema.InputBoxDescriptor{{
			Key:       "iso_b_key",
			ValueType: configschema.ValueString,
			Container: configschema.ContainerSingle,
		}},
	})

	if a.BlockOf("iso_b") != nil || b.BlockOf("iso_a") != nil {
		t.Fatal("registries leaked blocks into each other")
	}
	if _, ok := a.Lookup("iso_b_key"); ok {
		t.Fatal("iso_b_key leaked into registry a")
	}
	if len(a.Blocks()) != 1 || len(b.Blocks()) != 1 {
		t.Fatalf("block counts = %d/%d, want 1/1", len(a.Blocks()), len(b.Blocks()))
	}
}

// PatternURL rejects port-only authorities without a hostname.
func TestValidateURLRequiresHostname(t *testing.T) {
	d := configschema.InputBoxDescriptor{
		ValueType: configschema.ValueString,
		Container: configschema.ContainerSingle,
		Constraint: configschema.InputBoxConstraintDescriptor{
			StringConstraint: &configschema.StringConstraintDescriptor{Pattern: configschema.PatternURL},
		},
	}
	for _, v := range []string{"http://:8080", "https://:443/path"} {
		if err := configschema.Validate(d, v); err == nil {
			t.Errorf("Validate(%q) = nil, want a missing-hostname error", v)
		}
	}
}

func TestValidate(t *testing.T) {
	emailPattern := configschema.StringPattern{Expr: `^[^@\s]+@[^@\s]+\.[^@\s]+$`}
	cases := []struct {
		name  string
		d     configschema.InputBoxDescriptor
		value string
		ok    bool
	}{
		{"string 空串合法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle}, "", true},
		{"required 空串拒绝", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Required: true}}}, "", false},

		{"url 合法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Pattern: configschema.PatternURL}}}, "http://127.0.0.1:11434", true},
		{"url IPv6 合法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Pattern: configschema.PatternURL}}}, "http://[::1]:11434/v1", true},
		{"url 非必填空串合法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Pattern: configschema.PatternURL}}}, "", true},
		{"url 必填空串非法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Required: true, Pattern: configschema.PatternURL}}}, "", false},
		{"url 无 scheme 非法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Pattern: configschema.PatternURL}}}, "127.0.0.1:11434", false},
		{"url ftp 非法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Pattern: configschema.PatternURL}}}, "ftp://x/y", false},
		{"url 无主机名非法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Pattern: configschema.PatternURL}}}, "http://", false},

		{"自定义正则合法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Pattern: emailPattern}}}, "a@b.com", true},
		{"自定义正则非法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Pattern: emailPattern}}}, "not-an-email", false},

		{"int 闭区间收 64", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{IntConstraint: &configschema.IntConstraintDescriptor{Min: configschema.Ptr(1.0), Max: configschema.Ptr(64.0)}}}, "64", true},
		{"int 越上界拒 65", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{IntConstraint: &configschema.IntConstraintDescriptor{Min: configschema.Ptr(1.0), Max: configschema.Ptr(64.0)}}}, "65", false},
		{"int 非数字拒", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle}, "not-a-number", false},
		{"int 拒 NaN", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle}, "NaN", false},
		{"int 拒 +Inf", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle}, "+Inf", false},

		{"定点数存储 1 即 0.1 通过", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{IntConstraint: &configschema.IntConstraintDescriptor{Min: configschema.Ptr(0.0), MinExclusive: true, Shift: 1}}}, "1", true},
		{"定点数拒边界 0", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{IntConstraint: &configschema.IntConstraintDescriptor{Min: configschema.Ptr(0.0), MinExclusive: true, Shift: 1}}}, "0", false},
		{"定点数拒非整数 wire", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{IntConstraint: &configschema.IntConstraintDescriptor{Min: configschema.Ptr(0.0), MinExclusive: true, Shift: 1}}}, "0.5", false},
		{"定点数拒负数", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{IntConstraint: &configschema.IntConstraintDescriptor{Min: configschema.Ptr(0.0), MinExclusive: true, Shift: 1}}}, "-1", false},

		{"oneof 命中选项", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{
				Options: []configschema.Option{{Value: "a", Label: "A"}, {Value: "b", Label: "B"}},
			}}}, "b", true},
		{"oneof 未命中", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{
				Options: []configschema.Option{{Value: "a", Label: "A"}, {Value: "b", Label: "B"}},
			}}}, "c", false},

		{"动态数组合法正则", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerDynamicArray,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{ValidRegex: true}}}, `["^\\.","^x$"]`, true},
		{"动态数组空数组合法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerDynamicArray,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{ValidRegex: true}}}, `[]`, true},
		{"动态数组非 JSON 拒", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerDynamicArray,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{ValidRegex: true}}}, `not json`, false},
		{"动态数组非数组 JSON 拒", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerDynamicArray,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{ValidRegex: true}}}, `{"a":1}`, false},
		{"动态数组 JSON null 拒", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerDynamicArray}, `null`, false},
		{"动态数组非法正则项拒", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerDynamicArray,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{ValidRegex: true}}}, `["("]`, false},
		{"动态数组第二项非法正则", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerDynamicArray,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{ValidRegex: true}}}, `["^x$","("]`, false},

		{"secret 任意串合法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Secret: true}}}, "sk-xxx", true},
		{"secret 空串合法", configschema.InputBoxDescriptor{ValueType: configschema.ValueString, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{Secret: true}}}, "", true},

		{"坏描述符合法取值仍报错", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{}}}, "1", false},
		{"坏描述符任意取值报错", configschema.InputBoxDescriptor{ValueType: configschema.ValueInt, Container: configschema.ContainerSingle,
			Constraint: configschema.InputBoxConstraintDescriptor{StringConstraint: &configschema.StringConstraintDescriptor{}}}, "whatever", false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := configschema.Validate(c.d, c.value)
			if c.ok {
				if err != nil {
					t.Fatalf("期望校验通过，实际报错: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("期望校验失败，实际通过")
			}
			if err.Error() == "" {
				t.Fatalf("校验错误文案不能为空")
			}
		})
	}
}
