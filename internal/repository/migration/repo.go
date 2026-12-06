package migration

import (
	"time"

	"github.com/XingfenD/tag_file/internal/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Applied reports whether id already ran. It works on the caller's transaction
// so the marker check and the migration's writes commit together.
func Applied(tx *gorm.DB, id string) (bool, error) {
	var count int64
	err := tx.Model(&model.DataMigration{}).Where("id = ?", id).Count(&count).Error
	return count > 0, err
}

// Mark records id as applied. A concurrent process that wins the race leaves
// this a no-op instead of failing the transaction.
func Mark(tx *gorm.DB, id string) error {
	m := model.DataMigration{ID: id, AppliedAt: time.Now()}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&m).Error
}
