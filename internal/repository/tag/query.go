package tag

import (
	"errors"

	"github.com/XingfenD/tag_file/internal/model"
	sharedrepo "github.com/XingfenD/tag_file/internal/repository/repo"
	"gorm.io/gorm"
)

// FindOperation filters tags by columns; its only terminal is All(). The
// single-row lookup lives in ByIDOperation so a filter can never silently
// become a First() (and an id can never silently widen to a full-table scan).
type FindOperation struct {
	repo         *Repository
	name         *string
	catID        *uint
	pID          *uint
	filterParent bool
	preload      []string
}

// ByIDOperation looks up exactly one tag by primary key; its only terminal
// is Exec(), which answers (nil, nil) when the row is absent.
type ByIDOperation struct {
	repo    *Repository
	id      uint
	preload []string
}

func (r *Repository) FindByNames(names []string) ([]model.Tag, error) {
	if len(names) == 0 {
		return nil, nil
	}
	var tags []model.Tag
	err := r.db.Where("tag_name IN (?)", names).Find(&tags).Error
	return tags, err
}

func (r *Repository) Find() *FindOperation {
	return &FindOperation{repo: r}
}

func (r *Repository) ByID(id uint) *ByIDOperation {
	return &ByIDOperation{repo: r, id: id}
}

func (op *ByIDOperation) Preload(rel string) *ByIDOperation {
	op.preload = append(op.preload, rel)
	return op
}

func (op *ByIDOperation) Exec() (*model.Tag, error) {
	var tag model.Tag
	q := op.repo.db
	for _, p := range op.preload {
		q = q.Preload(p)
	}
	err := q.First(&tag, op.id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &tag, err
}

func (op *FindOperation) ByName(name string) *FindOperation {
	op.name = &name
	return op
}

func (op *FindOperation) Preload(rel string) *FindOperation {
	op.preload = append(op.preload, rel)
	return op
}

// All applies the accumulated filters and returns every matching row; with no
// filter set it is the whole tag table (the prompt's tag forest reads it that way).
func (op *FindOperation) All() ([]model.Tag, error) {
	q := op.repo.db
	for _, p := range op.preload {
		q = q.Preload(p)
	}
	if op.name != nil {
		q = q.Where("tag_name = ?", *op.name)
	}
	if op.catID != nil {
		q = q.Where("category_id = ?", *op.catID)
	}
	if op.filterParent {
		if op.pID == nil {
			q = q.Where("parent_id IS NULL")
		} else {
			q = q.Where("parent_id = ?", *op.pID)
		}
	}
	var tags []model.Tag
	err := q.Find(&tags).Error
	return tags, err
}

// ByParentAndName is the root-tag uniqueness gate: with a nil parentID it matches
// root tags across ALL categories, because root tag names are globally unique (a
// deliberate product rule, not an oversight) — never narrow it with catID. Nested
// tags are the exception: they are scoped to their parent.
func (op *FindOperation) ByParentAndName(parentID *uint, name string) *FindOperation {
	op.pID = parentID
	op.name = &name
	op.filterParent = true
	return op
}

func (op *FindOperation) ByNameAndCategory(name string, catID uint) *FindOperation {
	op.name = &name
	op.catID = &catID
	return op
}

type ListOperation struct {
	repo   *Repository
	catID  uint
	offset int
	limit  int
	plain  bool
}

func (r *Repository) List() *ListOperation {
	return &ListOperation{repo: r}
}

func (op *ListOperation) ByCategory(catID uint) *ListOperation {
	op.catID = catID
	return op
}

func (op *ListOperation) Offset(n int) *ListOperation {
	op.offset = n
	return op
}

// Plain skips the Category preload for callers that only read tag columns.
func (op *ListOperation) Plain() *ListOperation {
	op.plain = true
	return op
}

func (op *ListOperation) Limit(n int) *ListOperation {
	op.limit = n
	return op
}

// tagPathOrderSub materialises each tag's display path ("父 / 子") in a
// recursive CTE so paged reads can ORDER BY the path itself instead of the
// insertion id. Roots anchor the walk; a tag whose parent row is gone falls
// back to its own name (matching TagPathsByIDs), and a LEFT JOIN keeps rows a
// parent cycle could hide from the recursion.
const tagPathOrderSub = `(
	SELECT tags.*, COALESCE(tp.path, tags.tag_name) AS path
	FROM tags
	LEFT JOIN (
		WITH RECURSIVE tp(tag_id, path) AS (
			SELECT tag_id, tag_name FROM tags
			WHERE parent_id IS NULL OR parent_id NOT IN (SELECT tag_id FROM tags)
			UNION ALL
			SELECT t.tag_id, tp.path || ' / ' || t.tag_name
			FROM tags t JOIN tp ON t.parent_id = tp.tag_id
		)
		SELECT tag_id, path FROM tp
	) tp ON tp.tag_id = tags.tag_id
) AS tags`

func (op *ListOperation) Exec() ([]model.Tag, int64, error) {
	cq := op.repo.db.Model(&model.Tag{})
	q := op.repo.db.Model(&model.Tag{}).Table(tagPathOrderSub)
	if !op.plain {
		q = q.Preload("Category")
	}
	if op.catID > 0 {
		cq = cq.Where("category_id = ?", op.catID)
		q = q.Where("category_id = ?", op.catID)
	}
	return sharedrepo.Page[model.Tag](cq, q, "path", op.offset, op.limit)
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

func (op *SearchOperation) Exec() ([]model.Tag, int64, error) {
	pattern := "%" + op.keyword + "%"
	cq := op.repo.db.Model(&model.Tag{}).Where("tag_name LIKE ?", pattern)
	q := op.repo.db.Model(&model.Tag{}).Table(tagPathOrderSub).Preload("Category").Where("tags.tag_name LIKE ?", pattern)
	return sharedrepo.Page[model.Tag](cq, q, "path", op.offset, op.limit)
}

// GetDescendantIDs uses a recursive CTE to find all descendant tag IDs (including the root).
func (r *Repository) GetDescendantIDs(tagID uint) ([]uint, error) {
	return r.GetDescendantIDsMulti([]uint{tagID})
}

// GetDescendantIDsMulti returns every descendant id of the given roots,
// including the roots themselves. UNION (not UNION ALL) dedupes overlapping
// roots and makes a parent cycle terminate.
func (r *Repository) GetDescendantIDsMulti(tagIDs []uint) ([]uint, error) {
	if len(tagIDs) == 0 {
		return nil, nil
	}
	var ids []uint
	err := r.db.Raw(`
		WITH RECURSIVE descendants(id) AS (
			SELECT tag_id FROM tags WHERE tag_id IN ?
			UNION
			SELECT t.tag_id FROM tags t INNER JOIN descendants d ON t.parent_id = d.id
		)
		SELECT id FROM descendants
	`, tagIDs).Scan(&ids).Error
	return ids, err
}

// FindByCategoryName returns the tag of that name inside the category of that
// name in one joined statement, lowest tag id winning when duplicates predate
// the uniqueness rule.
func (r *Repository) FindByCategoryName(categoryName, tagName string) (*model.Tag, error) {
	var tag model.Tag
	err := r.db.Model(&model.Tag{}).
		Joins("JOIN tag_categories ON tag_categories.category_id = tags.category_id").
		Where("tag_categories.category_name = ? AND tags.tag_name = ?", categoryName, tagName).
		Order("tags.tag_id").
		First(&tag).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &tag, nil
}

func (r *Repository) Count() (int64, error) {
	var n int64
	err := r.db.Model(&model.Tag{}).Count(&n).Error
	return n, err
}
