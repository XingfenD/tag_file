package file

import (
	"log"

	"github.com/XingfenD/tag_file/internal/model"
	repoMigration "github.com/XingfenD/tag_file/internal/repository/migration"
	"github.com/XingfenD/tag_file/pkg/mediamime"
	"gorm.io/gorm"
)

// migrationFileTypeMimeRepair is the data_migrations ID for the one-time
// backfill of bare-extension file_type rows to MIME types.
const migrationFileTypeMimeRepair = "file_type_mime_repair_v1"

// RepairFileTypes rewrites "non-MIME" file_type rows (no "/" in the value) to
// mediamime.TypeByExtension. It runs once: the data_migrations marker makes
// every later startup an O(1) primary-key lookup instead of a full files table
// scan. Rows the fallback table does not know (.md and friends) and empty types
// recompute to themselves and are left untouched.
func RepairFileTypes(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		applied, err := repoMigration.Applied(tx, migrationFileTypeMimeRepair)
		if err != nil {
			return err
		}
		if applied {
			return nil
		}

		var files []model.File
		if err := tx.Where("file_type NOT LIKE ?", "%/%").Find(&files).Error; err != nil {
			return err
		}
		fixed := 0
		for i := range files {
			want := mediamime.TypeByExtension(files[i].FilePath)
			if want == "" || want == files[i].FileType {
				continue
			}
			if err := tx.Model(&files[i]).Update("file_type", want).Error; err != nil {
				return err
			}
			fixed++
		}
		if fixed > 0 {
			log.Printf("[file] repaired %d stored file type(s) to MIME form", fixed)
		}
		return repoMigration.Mark(tx, migrationFileTypeMimeRepair)
	})
}
