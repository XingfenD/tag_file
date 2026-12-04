package config

import (
	"errors"

	"github.com/XingfenD/tag_file/internal/model"
	sharedrepo "github.com/XingfenD/tag_file/internal/repository/repo"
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
	return sharedrepo.Page[model.Config](
		op.repo.db.Model(&model.Config{}), op.repo.db, "config_name", op.offset, op.limit)
}

// Count returns the number of config rows.
func (r *Repository) Count() (int64, error) {
	var n int64
	err := r.db.Model(&model.Config{}).Count(&n).Error
	return n, err
}
