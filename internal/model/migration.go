package model

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// DataMigration records a one-off data migration that has already run, so a
// startup check is a primary-key lookup rather than a full-table scan.
type DataMigration struct {
	ID        string    `gorm:"primaryKey;size:64"`
	AppliedAt time.Time `gorm:"not null"`
}

// MigrationApplied reports whether id already ran.
func MigrationApplied(db *gorm.DB, id string) (bool, error) {
	var count int64
	err := db.Model(&DataMigration{}).Where("id = ?", id).Count(&count).Error
	return count > 0, err
}

// MarkMigration records id as applied. A concurrent process that wins the race
// leaves this a no-op instead of failing the transaction.
func MarkMigration(db *gorm.DB, id string) error {
	m := DataMigration{ID: id, AppliedAt: time.Now()}
	return db.Clauses(clause.OnConflict{DoNothing: true}).Create(&m).Error
}
