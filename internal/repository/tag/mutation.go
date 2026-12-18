package tag

import (
	"errors"
	"fmt"

	"github.com/XingfenD/tag_file/internal/model"
	sharedrepo "github.com/XingfenD/tag_file/internal/repository/repo"
	"gorm.io/gorm"
)

type CreateOperation struct {
	repo *Repository
	tag  model.Tag
	cols []string
}

func (r *Repository) Create() *CreateOperation {
	return &CreateOperation{repo: r}
}

func (op *CreateOperation) SetCategoryID(v uint) *CreateOperation {
	op.cols = append(op.cols, "category_id")
	op.tag.CategoryID = v
	return op
}

func (op *CreateOperation) SetParentID(v *uint) *CreateOperation {
	op.cols = append(op.cols, "parent_id")
	op.tag.ParentID = v
	return op
}

func (op *CreateOperation) SetName(v string) *CreateOperation {
	op.cols = append(op.cols, "tag_name")
	op.tag.TagName = v
	return op
}

func (op *CreateOperation) SetDescription(v string) *CreateOperation {
	op.cols = append(op.cols, "description")
	op.tag.Description = v
	return op
}

func (op *CreateOperation) Exec() (*model.Tag, error) {
	if len(op.cols) > 0 {
		err := op.repo.db.Select(op.cols).Create(&op.tag).Error
		return &op.tag, err
	}
	err := op.repo.db.Create(&op.tag).Error
	return &op.tag, err
}

type UpdateOperation struct {
	repo *Repository
	tag  *model.Tag
	cols []string
}

func (r *Repository) Update(tag *model.Tag) *UpdateOperation {
	return &UpdateOperation{repo: r, tag: tag}
}

func (op *UpdateOperation) SetName(v string) *UpdateOperation {
	op.cols = append(op.cols, "tag_name")
	op.tag.TagName = v
	return op
}

func (op *UpdateOperation) SetDescription(v string) *UpdateOperation {
	op.cols = append(op.cols, "description")
	op.tag.Description = v
	return op
}

func (op *UpdateOperation) SetParentID(v *uint) *UpdateOperation {
	op.cols = append(op.cols, "parent_id")
	op.tag.ParentID = v
	return op
}

func (op *UpdateOperation) Exec() error {
	return sharedrepo.Update(op.repo.db, op.tag, op.cols)
}

type DeleteOperation struct {
	repo *Repository
	ids  []uint
}

// RootTagConflictError reports that promoting the deleted tags' children to
// roots would duplicate a root tag name; the delete transaction rolls back.
type RootTagConflictError struct {
	TagName string
}

func (e *RootTagConflictError) Error() string {
	return fmt.Sprintf("根标签 '%s' 重复", e.TagName)
}

func (r *Repository) Delete() *DeleteOperation {
	return &DeleteOperation{repo: r}
}

func (op *DeleteOperation) ByID(id uint) *DeleteOperation {
	op.ids = []uint{id}
	return op
}

func (op *DeleteOperation) Exec() error {
	_, err := op.exec()
	return err
}

func (op *DeleteOperation) ExecCount() (int64, error) {
	return op.exec()
}

// exec removes the selected tags and everything referencing them. Foreign keys
// stay off and AutoMigrate emits no useful constraints, so every step must run
// or deleted tags keep appearing as applied to files.
func (op *DeleteOperation) exec() (int64, error) {
	if len(op.ids) == 0 {
		return 0, errors.New("Delete: ID 未设置")
	}
	var deleted int64
	err := op.repo.db.Transaction(func(tx *gorm.DB) error {
		var ids []uint
		if err := tx.Model(&model.Tag{}).Where("tag_id IN ?", op.ids).Pluck("tag_id", &ids).Error; err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}

		// Root names are globally unique. Only promoted children can introduce
		// a new root, so check only their names rather than unrelated existing
		// duplicate roots (and skip the aggregate entirely when there are none).
		var promoted []string
		if err := tx.Model(&model.Tag{}).
			Where("parent_id IN ? AND tag_id NOT IN ?", ids, ids).
			Distinct("tag_name").
			Pluck("tag_name", &promoted).Error; err != nil {
			return err
		}
		if len(promoted) > 0 {
			var duplicates []string
			if err := tx.Model(&model.Tag{}).
				Where("tag_id NOT IN ?", ids).
				Where("(parent_id IS NULL OR parent_id IN ?)", ids).
				Where("tag_name IN ?", promoted).
				Group("tag_name").
				Having("COUNT(*) > 1").
				Order("tag_name").
				Limit(1).
				Pluck("tag_name", &duplicates).Error; err != nil {
				return err
			}
			if len(duplicates) > 0 {
				return &RootTagConflictError{TagName: duplicates[0]}
			}
		}

		type fileDelta struct {
			FileID uint `gorm:"column:file_id"`
			Rows   int  `gorm:"column:n"`
		}
		var deltas []fileDelta
		if err := tx.Model(&model.TagGroupTag{}).
			Select("file_id, COUNT(*) AS n").
			Where("tag_id IN ?", ids).
			Group("file_id").
			Scan(&deltas).Error; err != nil {
			return err
		}

		if err := tx.Where("tag_id IN ?", ids).Delete(&model.TagGroupTag{}).Error; err != nil {
			return err
		}
		if err := tx.Where("tag_id IN ?", ids).Delete(&model.TagValue{}).Error; err != nil {
			return err
		}
		// Children survive as roots; a dangling parent_id hides them from the
		// tree while they are still applied to files.
		if err := tx.Model(&model.Tag{}).Where("parent_id IN ?", ids).
			UpdateColumn("parent_id", gorm.Expr("NULL")).Error; err != nil {
			return err
		}
		if err := tx.Delete(&model.Tag{}, ids).Error; err != nil {
			return err
		}

		for _, d := range deltas {
			if err := tx.Model(&model.File{}).Where("file_id = ?", d.FileID).
				UpdateColumn("tag_cnt", gorm.Expr("MAX(tag_cnt - ?, 0)", d.Rows)).Error; err != nil {
				return err
			}
		}

		deleted = int64(len(ids))
		return nil
	})
	return deleted, err
}
