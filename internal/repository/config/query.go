package config

import (
	"errors"

	"github.com/XingfenD/tag_file/internal/model"
	"gorm.io/gorm"
)

func (r *Repository) Get(key string) (*model.Config, error) {
	var cfg model.Config
	err := r.db.Where("config_name = ?", key).First(&cfg).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &cfg, err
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

func (op *ListOperation) Exec() ([]model.Config, int64, error) {
	var total int64
	if err := op.repo.db.Model(&model.Config{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var cfgs []model.Config
	q := op.repo.db.Order("config_name")
	if op.limit > 0 {
		q = q.Offset(op.offset).Limit(op.limit)
	}
	err := q.Find(&cfgs).Error
	return cfgs, total, err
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

func (op *SearchOperation) Exec() ([]model.Config, int64, error) {
	pattern := "%" + op.keyword + "%"
	var total int64
	if err := op.repo.db.Model(&model.Config{}).Where("config_name LIKE ?", pattern).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var cfgs []model.Config
	q := op.repo.db.Where("config_name LIKE ?", pattern).Order("config_name")
	if op.limit > 0 {
		q = q.Offset(op.offset).Limit(op.limit)
	}
	err := q.Find(&cfgs).Error
	return cfgs, total, err
}

// Count returns the number of config rows.
func (r *Repository) Count() (int64, error) {
	var n int64
	err := r.db.Model(&model.Config{}).Count(&n).Error
	return n, err
}
