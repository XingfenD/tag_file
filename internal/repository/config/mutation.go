package config

import (
	"log"

	"github.com/XingfenD/tag_file/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (r *Repository) Set(key string, value string) error {
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "config_name"}},
		DoUpdates: clause.AssignmentColumns([]string{"config_value"}),
	}).Create(&model.Config{ConfigName: key, ConfigValue: value}).Error
}

func (r *Repository) SetMany(values map[string]string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		for key, value := range values {
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "config_name"}},
				DoUpdates: clause.AssignmentColumns([]string{"config_value"}),
			}).Create(&model.Config{ConfigName: key, ConfigValue: value}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

type UpdateOperation struct {
	repo *Repository
	cfg  *model.Config
	cols []string
}

func (r *Repository) Update(cfg *model.Config) *UpdateOperation {
	return &UpdateOperation{repo: r, cfg: cfg}
}

func (op *UpdateOperation) SetValue(v string) *UpdateOperation {
	op.cols = append(op.cols, "config_value")
	op.cfg.ConfigValue = v
	return op
}

func (op *UpdateOperation) Exec() error {
	if len(op.cols) == 0 {
		return op.repo.db.Save(op.cfg).Error
	}
	return op.repo.db.Model(op.cfg).Select(op.cols).Updates(*op.cfg).Error
}

func (r *Repository) Delete(key string) error {
	return r.db.Where("config_name = ?", key).Delete(&model.Config{}).Error
}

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
