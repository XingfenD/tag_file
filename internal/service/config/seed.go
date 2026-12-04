package config

import "github.com/XingfenD/tag_file/internal/model"

// SeedDefaults 遍历注册表只插缺失键：后注册的键仍能到达既有库（按首个键提前返回会
// 永远漏掉它们）。值与描述取自设置页在读的同一份描述符，新库与升级库不会和代码分叉。
func (s *Service) SeedDefaults() error {
	boxes := s.reg.All()
	items := make([]model.Config, 0, len(boxes))
	for _, box := range boxes {
		items = append(items, model.Config{
			ConfigName:  box.Key,
			ConfigValue: box.Default,
			Description: box.Description,
		})
	}
	return s.configRepo.SeedMissing(items)
}
