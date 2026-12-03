package category

import (
	"errors"

	"github.com/XingfenD/tag_file/internal/model"
	"gorm.io/gorm"
)

type FindOperation struct {
	repo *Repository
	id   *uint
	name *string
}

func (r *Repository) Find() *FindOperation {
	return &FindOperation{repo: r}
}

func (op *FindOperation) ByID(id uint) *FindOperation {
	op.id = &id
	return op
}

func (op *FindOperation) ByName(name string) *FindOperation {
	op.name = &name
	return op
}

func (op *FindOperation) Exec() (*model.TagCategory, error) {
	if op.id == nil && op.name == nil {
		return nil, errors.New("Find: ID 或名称未设置")
	}
	q := op.repo.db
	if op.id != nil {
		var cat model.TagCategory
		err := q.First(&cat, *op.id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return &cat, err
	}
	var cat model.TagCategory
	err := q.Where("category_name = ?", *op.name).First(&cat).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &cat, err
}

type ListOperation struct {
	repo   *Repository
	offset int
	limit  int
}

func (r *Repository) List() *ListOperation {
	return &ListOperation{repo: r}
}

func (op *ListOperation) Offset(n int) *ListOperation {
	op.offset = n
	return op
}

func (op *ListOperation) Limit(n int) *ListOperation {
	op.limit = n
	return op
}

func (op *ListOperation) Exec() ([]model.TagCategory, int64, error) {
	var total int64
	if err := op.repo.db.Model(&model.TagCategory{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var cats []model.TagCategory
	q := op.repo.db.Order("category_id")
	if op.limit > 0 {
		q = q.Offset(op.offset).Limit(op.limit)
	}
	err := q.Find(&cats).Error
	return cats, total, err
}

type SearchOperation struct {
	repo    *Repository
	keyword string
	offset  int
	limit   int
}

func (r *Repository) Search() *SearchOperation {
	return &SearchOperation{repo: r}
}

func (op *SearchOperation) ByName(kw string) *SearchOperation {
	op.keyword = kw
	return op
}

func (op *SearchOperation) Offset(n int) *SearchOperation {
	op.offset = n
	return op
}

func (op *SearchOperation) Limit(n int) *SearchOperation {
	op.limit = n
	return op
}

func (op *SearchOperation) Exec() ([]model.TagCategory, int64, error) {
	pattern := "%" + op.keyword + "%"
	var total int64
	if err := op.repo.db.Model(&model.TagCategory{}).Where("category_name LIKE ?", pattern).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var cats []model.TagCategory
	q := op.repo.db.Where("category_name LIKE ?", pattern).Order("category_id")
	if op.limit > 0 {
		q = q.Offset(op.offset).Limit(op.limit)
	}
	err := q.Find(&cats).Error
	return cats, total, err
}

func (r *Repository) HasTags(categoryID uint) (bool, error) {
	var count int64
	err := r.db.Model(&model.Tag{}).Where("category_id = ?", categoryID).Count(&count).Error
	return count > 0, err
}

// Count returns the number of category rows.
func (r *Repository) Count() (int64, error) {
	var n int64
	err := r.db.Model(&model.TagCategory{}).Count(&n).Error
	return n, err
}
