package category

import (
	"github.com/XingfenD/tag_file/internal/model"
)

type CreateOperation struct {
	repo *Repository
	cat  model.TagCategory
	cols []string
}

func (r *Repository) Create() *CreateOperation {
	return &CreateOperation{repo: r}
}

func (op *CreateOperation) SetName(v string) *CreateOperation {
	op.cols = append(op.cols, "category_name")
	op.cat.CategoryName = v
	return op
}

func (op *CreateOperation) SetDescription(v string) *CreateOperation {
	op.cols = append(op.cols, "description")
	op.cat.Description = v
	return op
}

func (op *CreateOperation) Exec() (*model.TagCategory, error) {
	if len(op.cols) > 0 {
		err := op.repo.db.Select(op.cols).Create(&op.cat).Error
		return &op.cat, err
	}
	err := op.repo.db.Create(&op.cat).Error
	return &op.cat, err
}

type UpdateOperation struct {
	repo *Repository
	cat  *model.TagCategory
	cols []string
}

func (r *Repository) Update(cat *model.TagCategory) *UpdateOperation {
	return &UpdateOperation{repo: r, cat: cat}
}

func (op *UpdateOperation) SetName(v string) *UpdateOperation {
	op.cols = append(op.cols, "category_name")
	op.cat.CategoryName = v
	return op
}

func (op *UpdateOperation) SetDescription(v string) *UpdateOperation {
	op.cols = append(op.cols, "description")
	op.cat.Description = v
	return op
}

func (op *UpdateOperation) Exec() error {
	if len(op.cols) == 0 {
		return op.repo.db.Save(op.cat).Error
	}
	return op.repo.db.Model(op.cat).Select(op.cols).Updates(*op.cat).Error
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
	if op.id != nil {
		return op.repo.db.Delete(&model.TagCategory{}, *op.id).Error
	}
	return op.repo.db.Where("category_name = ?", *op.name).Delete(&model.TagCategory{}).Error
}
