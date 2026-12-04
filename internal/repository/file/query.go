package file

import (
	"errors"
	"strings"
	"unicode/utf8"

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
	if op.id == nil && op.path == nil {
		return nil, errors.New("Find: ID 或路径未设置")
	}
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
	prefix := escapeLike(dir)
	if len(prefix) > 0 && prefix[len(prefix)-1] != '/' {
		prefix += "/"
	}
	err := r.db.Where(`file_path LIKE ? ESCAPE '\' AND file_path NOT LIKE ? ESCAPE '\'`, prefix+"%", prefix+"%/%").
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
	if err := op.repo.db.Model(&model.File{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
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
	if err := op.repo.db.Model(&model.File{}).Where("file_name LIKE ? OR file_path LIKE ?", pattern, pattern).Count(&total).Error; err != nil {
		return nil, 0, err
	}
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
	var err error
	if pool.Remaining == 0 {
		// Nothing survives the exclusion: draw from the whole scope directly
		// instead of paying for a query that cannot match.
		pool.Exhausted = pool.Total > 0
		err = op.base().Order("RANDOM()").Take(&file).Error
	} else {
		err = q.Order("RANDOM()").Take(&file).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			pool.Exhausted = pool.Total > 0
			err = op.base().Order("RANDOM()").Take(&file).Error
		}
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

// CountFiles returns the indexed file total and how many are marked done in
// one row, which is the home console's completion ratio.
func (r *Repository) CountFiles() (total, done int64, err error) {
	var row struct {
		Total int64
		Done  int64
	}
	err = r.db.Model(&model.File{}).
		Select("COUNT(*) AS total, COALESCE(SUM(CASE WHEN tag_done THEN 1 ELSE 0 END), 0) AS done").
		Scan(&row).Error
	return row.Total, row.Done, err
}

// FindIDsByPaths resolves a batch of paths to their file ids in chunks of 500.
// Paths that are not indexed simply do not appear in the result.
func (r *Repository) FindIDsByPaths(paths []string) (map[string]uint, error) {
	index := make(map[string]uint, len(paths))
	if len(paths) == 0 {
		return index, nil
	}
	const chunk = 500
	for start := 0; start < len(paths); start += chunk {
		end := start + chunk
		if end > len(paths) {
			end = len(paths)
		}
		var rows []struct {
			FileID   uint   `gorm:"column:file_id"`
			FilePath string `gorm:"column:file_path"`
		}
		if err := r.db.Model(&model.File{}).
			Select("file_id, file_path").
			Where("file_path IN ?", paths[start:end]).
			Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			index[row.FilePath] = row.FileID
		}
	}
	return index, nil
}

// FindPathsUnder lists the files under prefix (workspace-relative, trailing
// slash: "" is the workspace root) in one query. recursive=false keeps the
// direct children only. The range comparison stays byte-exact, so a directory
// name containing % or _ needs no escaping.
func (r *Repository) FindPathsUnder(prefix string, recursive bool) ([]model.File, error) {
	if prefix != "" && !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	q := r.db.Model(&model.File{}).Select("file_id, file_path")
	if prefix != "" {
		// Half-open range [prefix, upper): every path that starts with the
		// slash-terminated prefix sorts inside it, and nothing else does.
		// Bumping the trailing '/' to '0' keeps the bound byte-exact.
		upper := prefix[:len(prefix)-1] + string(prefix[len(prefix)-1]+1)
		q = q.Where("file_path >= ? AND file_path < ?", prefix, upper)
	}
	if !recursive {
		// substr counts characters, so the prefix length handed to it is its
		// rune count; a byte length breaks every non-ASCII directory name.
		q = q.Where("instr(substr(file_path, ?), '/') = 0", utf8.RuneCountInString(prefix)+1)
	}
	var files []model.File
	err := q.Order("file_path").Find(&files).Error
	return files, err
}

// escapeLike neutralises the LIKE metacharacters in a literal path segment.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
