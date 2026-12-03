package config

import (
	"github.com/XingfenD/tag_file/internal/model"
	"gorm.io/gorm/clause"
)

func (r *Repository) Set(key string, value string) error {
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "config_name"}},
		DoUpdates: clause.AssignmentColumns([]string{"config_value"}),
	}).Create(&model.Config{ConfigName: key, ConfigValue: value}).Error
}

func (r *Repository) SetMany(values map[string]string) error {
	if len(values) == 0 {
		return nil
	}
	rows := make([]model.Config, 0, len(values))
	for key, value := range values {
		rows = append(rows, model.Config{ConfigName: key, ConfigValue: value})
	}
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "config_name"}},
		DoUpdates: clause.AssignmentColumns([]string{"config_value"}),
	}).Create(&rows).Error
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
	if len(items) == 0 {
		return nil
	}
	// DO NOTHING keeps every existing value: seeding is additive only.
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "config_name"}},
		DoNothing: true,
	}).Create(&items).Error
}
