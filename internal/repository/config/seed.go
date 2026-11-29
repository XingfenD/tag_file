package config

import (
	"log"

	"github.com/XingfenD/tag_file/internal/model"
)

// SeedMissing inserts only the config rows that are absent, keeping every
// customized value. Idempotence is per key: rerunning with the same items
// seeds nothing new.
func (r *Repository) SeedMissing(items []model.Config) error {
	for _, item := range items {
		var count int64
		if err := r.db.Model(&model.Config{}).Where("config_name = ?", item.ConfigName).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			continue
		}
		if err := r.db.Create(&item).Error; err != nil {
			log.Printf("[config] seed default config %s: %v", item.ConfigName, err)
		}
	}
	return nil
}
