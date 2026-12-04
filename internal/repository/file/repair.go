package file

import (
	"log"

	"github.com/XingfenD/tag_file/internal/model"
	repoMigration "github.com/XingfenD/tag_file/internal/repository/migration"
	"gorm.io/gorm"
)

const migrationFileTypeMimeRepair = "file_type_mime_repair_v1"

// RepairNonMIMETypes rewrites rows whose file_type has no "/" to resolve(path).
// The updates and the data_migrations marker commit together, so a crash can
// neither leave a half-repaired table nor re-run the full scan.
func (r *Repository) RepairNonMIMETypes(resolve func(path string) string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		applied, err := repoMigration.Applied(tx, migrationFileTypeMimeRepair)
		if err != nil {
			return err
		}
		if applied {
			return nil
		}

		var files []model.File
		// NULL is not a MIME type either: "NOT LIKE" evaluates to NULL for it, so
		// the IS NULL arm is what keeps such rows from being marked as reviewed.
		if err := tx.Where("file_type IS NULL OR file_type NOT LIKE ?", "%/%").Find(&files).Error; err != nil {
			return err
		}
		fixed := 0
		for i := range files {
			want := resolve(files[i].FilePath)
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
