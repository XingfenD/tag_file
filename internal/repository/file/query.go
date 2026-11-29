package file

import (
	"errors"

	"github.com/XingfenD/tag_file/internal/model"
	"gorm.io/gorm"
)

type FindOperation struct {
	repo *Repository
	id   *uint
	path *string
}

func (r *Repository) Find() *FindOperation {
	return &FindOperation{repo: r}
}

func (op *FindOperation) ByID(id uint) *FindOperation {
	op.id = &id
	return op
}

func (op *FindOperation) ByPath(path string) *FindOperation {
	op.path = &path
	return op
}

func (op *FindOperation) Exec() (*model.File, error) {
	q := op.repo.db
	if op.id != nil {
		var file model.File
		err := q.First(&file, *op.id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return &file, err
	}
	var file model.File
	err := q.Where("file_path = ?", *op.path).First(&file).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &file, err
}

// FindByIDs loads file rows for the given ids in one query. A missing id is
// simply absent from the result.
func (r *Repository) FindByIDs(ids []uint) ([]model.File, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var files []model.File
	err := r.db.Where("file_id IN ?", ids).Find(&files).Error
	return files, err
}

type ListOperation struct {
	repo   *Repository
	offset int
	limit  int
}

// ListByDir returns files in a specific directory (direct children only).
func (r *Repository) ListByDir(dir string) ([]model.File, error) {
	var files []model.File
	if dir == "." || dir == "" {
		err := r.db.Where("file_path NOT LIKE ?", "%/%").
			Order("file_path").Find(&files).Error
		return files, err
	}
	prefix := dir
	if len(prefix) > 0 && prefix[len(prefix)-1] != '/' {
		prefix += "/"
	}
	err := r.db.Where("file_path LIKE ? AND file_path NOT LIKE ?", prefix+"%", prefix+"%/%").
		Order("file_path").Find(&files).Error
	return files, err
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

func (op *ListOperation) Exec() ([]model.File, int64, error) {
	var total int64
	op.repo.db.Model(&model.File{}).Count(&total)
	var files []model.File
	q := op.repo.db.Order("file_path")
	if op.limit > 0 {
		q = q.Offset(op.offset).Limit(op.limit)
	}
	err := q.Find(&files).Error
	return files, total, err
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

func (op *SearchOperation) Exec() ([]model.File, int64, error) {
	pattern := "%" + op.keyword + "%"
	var total int64
	op.repo.db.Model(&model.File{}).Where("file_name LIKE ? OR file_path LIKE ?", pattern, pattern).Count(&total)
	var files []model.File
	q := op.repo.db.Where("file_name LIKE ? OR file_path LIKE ?", pattern, pattern).Order("file_path")
	if op.limit > 0 {
		q = q.Offset(op.offset).Limit(op.limit)
	}
	err := q.Find(&files).Error
	return files, total, err
}

// RandomPool describes the candidate set a random pick was drawn from.
type RandomPool struct {
	Total     int64
	Remaining int64
	Exhausted bool
}

type RandomOperation struct {
	repo    *Repository
	scope   string
	exclude []uint
}

func (r *Repository) Random() *RandomOperation {
	return &RandomOperation{repo: r}
}

// Scope narrows the pool: "todo" skips files already marked done,
// "untagged" skips files carrying at least one tag, "all" narrows nothing.
func (op *RandomOperation) Scope(scope string) *RandomOperation {
	op.scope = scope
	return op
}

// Exclude drops already-shown file ids from the pool.
func (op *RandomOperation) Exclude(ids []uint) *RandomOperation {
	op.exclude = ids
	return op
}

func (op *RandomOperation) base() *gorm.DB {
	q := op.repo.db.Model(&model.File{})
	switch op.scope {
	case "todo":
		q = q.Where("tag_done = ?", false)
	case "untagged":
		q = q.Where("tag_cnt = ?", 0)
	}
	return q
}

// Exec draws one file at random. When every candidate has already been shown,
// it draws again from the whole scope and marks the pool exhausted, so a
// recommendation loop never dead-ends. A nil file with no error means the
// scope itself is empty.
func (op *RandomOperation) Exec() (*model.File, *RandomPool, error) {
	var pool RandomPool
	if err := op.base().Count(&pool.Total).Error; err != nil {
		return nil, nil, err
	}

	q := op.base()
	if len(op.exclude) > 0 {
		q = q.Where("file_id NOT IN ?", op.exclude)
	}
	if err := q.Count(&pool.Remaining).Error; err != nil {
		return nil, nil, err
	}

	var file model.File
	err := q.Order("RANDOM()").Take(&file).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		pool.Exhausted = pool.Total > 0
		err = op.base().Order("RANDOM()").Take(&file).Error
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, &pool, nil
	}
	if err != nil {
		return nil, &pool, err
	}
	return &file, &pool, nil
}

func (r *Repository) GetIndexedPaths() (map[string]bool, error) {
	var paths []string
	err := r.db.Model(&model.File{}).Select("file_path").Find(&paths).Error
	if err != nil {
		return nil, err
	}
	m := make(map[string]bool, len(paths))
	for _, p := range paths {
		m[p] = true
	}
	return m, nil
}
