package model

import "time"

// DataMigration records a one-off data migration that has already run, so a
// startup check is a primary-key lookup rather than a full-table scan.
type DataMigration struct {
	ID        string    `gorm:"primaryKey;size:64"`
	AppliedAt time.Time `gorm:"not null"`
}
