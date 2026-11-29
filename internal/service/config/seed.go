package config

import (
	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/config/schema"
)

// SeedDefaults walks the config block registry and inserts only the input boxes
// that are missing, so boxes registered later still reach an existing database
// (an early return on the first key would skip them forever). Value and
// description come from the InputBoxDescriptor declaration the settings page
// already reads, so a fresh database and an upgraded one cannot disagree with
// what the code actually uses.
func (s *Service) SeedDefaults() error {
	boxes := schema.All()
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
