package ai

import "github.com/XingfenD/tag_file/pkg/configschema"

// 本文件把 AI 识别用到的 21 个配置键登记进块注册表，供 schema 消费方
// 与写入校验读取。默认值与边界都引用 config.go 里的常量：注册表只做声明，
// 取值语义仍住在消费方，因此展示的默认值和 Settings 的回落值不可能不一致。
// ai_provider 是封闭枚举，per-provider 的地址/模型/密钥按它条件显隐；
// 整理端点组（ai_refine_*）声明在识图组之后、抽帧字段之前，枚举 off 为首项
// 与默认值，其条件字段挂 ai_refine_provider——与识图组互不干扰；
// 两组 provider 的条件字段一律按「地址 → 模型 → 密钥」同序声明，前端按
// 序位分槽渲染，切换端点类型时其余配置项位置不动。
// ai_frame_interval 是定点数：wire 整数 10 = 显示 1.0 秒（Shift=1），
// 最小值 0 开区间（0 会让抽帧失去意义），故 Max 留空。
func ConfigBlock() configschema.ConfigBlockDescriptor {
	vision := providerFieldSet{
		ProviderKey: KeyProvider,
		Ollama: providerInputs{
			URL:   providerInput{Key: KeyOllamaURL, Default: DefaultOllamaURL},
			Model: providerInput{Key: KeyOllamaModel, Default: DefaultOllamaModel},
		},
		OpenAI: providerInputs{
			URL:    providerInput{Key: KeyOpenAIURL, Default: DefaultOpenAIURL},
			Model:  providerInput{Key: KeyOpenAIModel, Default: DefaultOpenAIModel},
			APIKey: providerInput{Key: KeyOpenAIAPIKey, Default: DefaultOpenAIAPIKey},
		},
		Anthropic: providerInputs{
			URL:    providerInput{Key: KeyAnthropicURL, Default: DefaultAnthropicURL},
			Model:  providerInput{Key: KeyAnthropicModel, Default: DefaultAnthropicModel},
			APIKey: providerInput{Key: KeyAnthropicAPIKey, Default: DefaultAnthropicAPIKey},
		},
	}
	refine := providerFieldSet{
		ProviderKey: KeyRefineProvider,
		LabelPrefix: "整理 ",
		Ollama: providerInputs{
			URL:   providerInput{Key: KeyRefineOllamaURL, Default: DefaultOllamaURL},
			Model: providerInput{Key: KeyRefineOllamaModel, Default: DefaultOllamaModel},
		},
		OpenAI: providerInputs{
			URL:    providerInput{Key: KeyRefineOpenAIURL, Default: DefaultOpenAIURL},
			Model:  providerInput{Key: KeyRefineOpenAIModel, Default: DefaultOpenAIModel},
			APIKey: providerInput{Key: KeyRefineOpenAIAPIKey, Default: DefaultOpenAIAPIKey},
		},
		Anthropic: providerInputs{
			URL:    providerInput{Key: KeyRefineAnthropicURL, Default: DefaultAnthropicURL},
			Model:  providerInput{Key: KeyRefineAnthropicModel, Default: DefaultAnthropicModel},
			APIKey: providerInput{Key: KeyRefineAnthropicAPIKey, Default: DefaultAnthropicAPIKey},
		},
	}

	boxes := []*configschema.InputBoxDescriptor{
		{
			Key:       KeyProvider,
			Label:     "推理端点类型",
			ValueType: configschema.ValueString,
			Container: configschema.ContainerSingle,
			Default:   DefaultProvider,
			Constraint: configschema.InputBoxConstraintDescriptor{
				StringConstraint: &configschema.StringConstraintDescriptor{
					Options: []configschema.Option{
						{Value: ProviderOllama, Label: "Ollama"},
						{Value: ProviderOpenAI, Label: "OpenAI 兼容"},
						{Value: ProviderAnthropic, Label: "Anthropic"},
					},
				},
			},
		},
	}
	boxes = append(boxes, vision.inputBoxes()...)
	// 整理端点组：URL/模型/密钥的默认值直接复用识图组常量，两组声明
	// 不可能漂移；枚举默认 off，新库开箱即是单段行为。
	boxes = append(boxes,
		&configschema.InputBoxDescriptor{
			Key:         KeyRefineProvider,
			Label:       "整理端点类型",
			Description: "可选的二阶段文本模型，用于汇总多帧识图结果并规整标签；关闭则直接使用单阶段识图结果",
			ValueType:   configschema.ValueString,
			Container:   configschema.ContainerSingle,
			Default:     DefaultRefineProvider,
			Constraint: configschema.InputBoxConstraintDescriptor{
				StringConstraint: &configschema.StringConstraintDescriptor{
					Options: []configschema.Option{
						{Value: RefineOff, Label: "关闭"},
						{Value: ProviderOllama, Label: "Ollama"},
						{Value: ProviderOpenAI, Label: "OpenAI 兼容"},
						{Value: ProviderAnthropic, Label: "Anthropic"},
					},
				},
			},
		},
	)
	boxes = append(boxes, refine.inputBoxes()...)
	boxes = append(boxes,
		&configschema.InputBoxDescriptor{
			Key:         KeyFrameInterval,
			Label:       "抽帧间隔",
			Description: "视频最小抽帧间隔；长视频会自动放大间隔以覆盖全片，分镜切换点始终额外采样",
			Unit:        "秒",
			ValueType:   configschema.ValueInt,
			Container:   configschema.ContainerSingle,
			Default:     DefaultFrameInterval,
			Constraint: configschema.InputBoxConstraintDescriptor{
				IntConstraint: &configschema.IntConstraintDescriptor{
					Min:          configschema.Ptr(0.0),
					MinExclusive: true,
					Shift:        FrameIntervalShift,
				},
			},
		},
		&configschema.InputBoxDescriptor{
			// 上限取自 MaxDiffThreshold：dHash 是 64 位，阈值超过 64 会丢弃
			// 除首帧外的所有帧。
			Key:         KeyDiffThreshold,
			Label:       "近似帧过滤阈值",
			Description: "相邻帧 dHash 汉明距离阈值（1–64）；数值越大去重越激进，保留的帧越少",
			ValueType:   configschema.ValueInt,
			Container:   configschema.ContainerSingle,
			Default:     DefaultDiffThreshold,
			Constraint: configschema.InputBoxConstraintDescriptor{
				IntConstraint: &configschema.IntConstraintDescriptor{
					Min: configschema.Ptr(1.0),
					Max: configschema.Ptr(float64(MaxDiffThreshold)),
				},
			},
		},
		&configschema.InputBoxDescriptor{
			Key:       KeyMaxFrames,
			Label:     "单视频最大帧数",
			ValueType: configschema.ValueInt,
			Container: configschema.ContainerSingle,
			Default:   DefaultMaxFrames,
			Constraint: configschema.InputBoxConstraintDescriptor{
				IntConstraint: &configschema.IntConstraintDescriptor{
					Min: configschema.Ptr(1.0),
					Max: configschema.Ptr(float64(MaxFramesLimit)),
				},
			},
		},
	)

	return configschema.ConfigBlockDescriptor{
		ID:                     "ai",
		Title:                  "AI 识别",
		Order:                  2,
		InputBoxDescriptorList: boxes,
	}
}

// providerInput is one endpoint field's config key and seeded default.
type providerInput struct {
	Key     string
	Default string
}

// providerInputs groups the three fields a provider exposes. Ollama has no API
// key, so its APIKey stays zero and the generator skips it.
type providerInputs struct {
	URL, Model, APIKey providerInput
}

// providerFieldSet is one stage's endpoint declaration. The vision and refine
// groups differ only in their provider key, label prefix, and config keys, so
// one generator keeps the two from drifting.
type providerFieldSet struct {
	ProviderKey string
	LabelPrefix string
	Ollama      providerInputs
	OpenAI      providerInputs
	Anthropic   providerInputs
}

// inputBoxes renders the stage's fields in declaration order: URL → model →
// key, provider by provider. Conditional visibility hangs off the stage's own
// provider key.
func (set providerFieldSet) inputBoxes() []*configschema.InputBoxDescriptor {
	var boxes []*configschema.InputBoxDescriptor
	// URL 字段带必填 + URL 格式；模型与密钥字段是自由文本。
	urlBox := func(input providerInput, provider, label, description string) {
		if input.Key == "" {
			return
		}
		boxes = append(boxes, &configschema.InputBoxDescriptor{
			Key:         input.Key,
			Label:       set.LabelPrefix + label,
			Description: description,
			ShowIf:      &configschema.Condition{Key: set.ProviderKey, Equals: provider},
			ValueType:   configschema.ValueString,
			Container:   configschema.ContainerSingle,
			Default:     input.Default,
			Constraint: configschema.InputBoxConstraintDescriptor{
				StringConstraint: &configschema.StringConstraintDescriptor{Required: true, Format: configschema.FormatURL},
			},
		})
	}
	textBox := func(input providerInput, provider, label string) {
		if input.Key == "" {
			return
		}
		boxes = append(boxes, &configschema.InputBoxDescriptor{
			Key:       input.Key,
			Label:     set.LabelPrefix + label,
			ShowIf:    &configschema.Condition{Key: set.ProviderKey, Equals: provider},
			ValueType: configschema.ValueString,
			Container: configschema.ContainerSingle,
			Default:   input.Default,
		})
	}
	secretBox := func(input providerInput, provider, label string) {
		if input.Key == "" {
			return
		}
		boxes = append(boxes, &configschema.InputBoxDescriptor{
			Key:       input.Key,
			Label:     set.LabelPrefix + label,
			ShowIf:    &configschema.Condition{Key: set.ProviderKey, Equals: provider},
			ValueType: configschema.ValueString,
			Container: configschema.ContainerSingle,
			Default:   input.Default,
			Constraint: configschema.InputBoxConstraintDescriptor{
				StringConstraint: &configschema.StringConstraintDescriptor{Secret: true},
			},
		})
	}

	const openAIDescription = "OpenAI 兼容服务地址，须包含 /v1 前缀（如 https://api.openai.com/v1）"
	urlBox(set.Ollama.URL, ProviderOllama, "Ollama 服务地址", "")
	textBox(set.Ollama.Model, ProviderOllama, "Ollama 模型ID")
	urlBox(set.OpenAI.URL, ProviderOpenAI, "OpenAI 服务地址", openAIDescription)
	textBox(set.OpenAI.Model, ProviderOpenAI, "OpenAI 模型ID")
	secretBox(set.OpenAI.APIKey, ProviderOpenAI, "OpenAI API Key")
	urlBox(set.Anthropic.URL, ProviderAnthropic, "Anthropic 服务地址", "")
	textBox(set.Anthropic.Model, ProviderAnthropic, "Anthropic 模型ID")
	secretBox(set.Anthropic.APIKey, ProviderAnthropic, "Anthropic API Key")
	return boxes
}
