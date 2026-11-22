package model

import "gorm.io/gorm"

// Migrate is the single schema definition for the whole app: bootstrap.InitDB,
// app wiring, and every test database go through it so a fresh DB and a test DB
// can never drift from what the code uses. Schema changes are AutoMigrate-only —
// no raw SQL migrations.
func Migrate(db *gorm.DB) error {
	return db.AutoMigrate(
		&File{},
		&TagGroup{},
		&TagGroupTag{},
		&TagCategory{},
		&Tag{},
		&TagValue{},
		&TagSchema{},
		&TagSchemaField{},
		&Config{},
		&AITask{},
		&AISuggestion{},
		&AIFrameOutput{},
		&DataMigration{},
	)
}
