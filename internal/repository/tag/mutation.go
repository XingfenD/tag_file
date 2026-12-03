package tag

import (
	"errors"

	"github.com/XingfenD/tag_file/internal/model"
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
	if len(op.cols) == 0 {
		return op.repo.db.Save(op.tag).Error
	}
	return op.repo.db.Model(op.tag).Select(op.cols).Updates(*op.tag).Error
}

type DeleteOperation struct {
	repo *Repository
	id   *uint
	name *string
}

func (r *Repository) Delete() *DeleteOperation {
	return &DeleteOperation{repo: r}
}

func (op *DeleteOperation) ByID(id uint) *DeleteOperation {
	op.id = &id
	return op
}

func (op *DeleteOperation) ByName(name string) *DeleteOperation {
	op.name = &name
	return op
}

func (op *DeleteOperation) Exec() error {
	_, err := op.exec()
	return err
}

func (op *DeleteOperation) ExecCount() (int64, error) {
	return op.exec()
}

// exec removes the selected tags together with everything that references them.
// Nothing here is enforced by the database (foreign keys stay off, and
// AutoMigrate emits no useful constraints), so skipping any step leaves rows
// that keep presenting a deleted tag as still applied to a file.
func (op *DeleteOperation) exec() (int64, error) {
	if op.id == nil && op.name == nil {
		return 0, errors.New("Delete: ID 或名称未设置")
	}
	var deleted int64
	err := op.repo.db.Transaction(func(tx *gorm.DB) error {
		targets := tx.Model(&model.Tag{})
		if op.id != nil {
			targets = targets.Where("tag_id = ?", *op.id)
		} else {
			targets = targets.Where("tag_name = ?", *op.name)
		}
		var ids []uint
		if err := targets.Pluck("tag_id", &ids).Error; err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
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
