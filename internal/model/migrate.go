package model

import "gorm.io/gorm"

// Migrate is the single schema definition for bootstrap, app wiring, and test
// databases; schema changes are AutoMigrate-only with no raw SQL migrations.
func Migrate(db *gorm.DB) error {
	return db.AutoMigrate(
		&File{},
		&TagGroup{},
		&TagGroupTag{},
		&TagCategory{},
		&Tag{},
		&TagValue{},
		&Config{},
		&AITask{},
		&AISuggestion{},
		&AIFrameOutput{},
		&DataMigration{},
	)
}
