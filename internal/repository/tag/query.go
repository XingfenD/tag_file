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

// TagWithPath is one tag row with its computed display path from the query.
type TagWithPath struct {
	model.Tag
	Path string `gorm:"column:path"`
}

// LibraryRow is the narrow projection loadTagLibrary consumes.
type LibraryRow struct {
	TagID        uint   `gorm:"column:tag_id"`
	TagName      string `gorm:"column:tag_name"`
	CategoryName string `gorm:"column:category_name"`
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

// ByParentAndName is the root-tag uniqueness gate: nil parentID matches root
// tags across ALL categories — root names are globally unique (product rule,
// never narrow it with catID). Nested tags are scoped to their parent.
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

// 分页读按显示路径排序；孤父或整段成环时没有可达路径，回退为自身 tag_name。
// 深度窗口与 TagIndex 一致：只保留末 21 个名字，超出时加 "... / "。
const tagPathOrderSub = `(
	SELECT tags.*,
		CASE WHEN tp.depth > 21 THEN '... / ' || tp.path ELSE COALESCE(tp.path, tags.tag_name) END AS path
	FROM tags
	LEFT JOIN (
		WITH RECURSIVE tp(tag_id, path, depth) AS (
			SELECT tag_id, tag_name, 1 FROM tags
			WHERE parent_id IS NULL OR parent_id NOT IN (SELECT tag_id FROM tags)
			UNION ALL
			SELECT t.tag_id,
				CASE WHEN tp.depth >= 21
					THEN substr(tp.path, instr(tp.path, ' / ') + 3) || ' / ' || t.tag_name
					ELSE tp.path || ' / ' || t.tag_name END,
				MIN(tp.depth + 1, 22)
			FROM tags t JOIN tp ON t.parent_id = tp.tag_id
		)
		SELECT tag_id, path, depth FROM tp
	) tp ON tp.tag_id = tags.tag_id
) AS tags`

// ListWithPath returns one page ordered by display path and id. Category names
// are preloaded only for the all-categories listing; callers with a category id
// already know the name.
func (r *Repository) ListWithPath(categoryID uint, offset, limit int) ([]TagWithPath, int64, error) {
	cq := r.db.Model(&model.Tag{})
	q := r.db.Model(&TagWithPath{}).Table(tagPathOrderSub)
	if categoryID == 0 {
		q = q.Preload("Category")
	} else {
		cq = cq.Where("category_id = ?", categoryID)
		q = q.Where("category_id = ?", categoryID)
	}
	return sharedrepo.Page[TagWithPath](cq, q, "path, tag_id", offset, limit)
}

// SearchWithPath matches tag names inside an optional category, ordered by
// display path and id, without loading category relations.
func (r *Repository) SearchWithPath(categoryID uint, keyword string, offset, limit int) ([]TagWithPath, int64, error) {
	pattern := "%" + sharedrepo.EscapeLike(keyword) + "%"
	cq := r.db.Model(&model.Tag{}).Where("tag_name LIKE ? ESCAPE '\\'", pattern)
	q := r.db.Model(&TagWithPath{}).Table(tagPathOrderSub).
		Where("tags.tag_name LIKE ? ESCAPE '\\'", pattern)
	if categoryID > 0 {
		cq = cq.Where("category_id = ?", categoryID)
		q = q.Where("category_id = ?", categoryID)
	}
	return sharedrepo.Page[TagWithPath](cq, q, "path, tag_id", offset, limit)
}

// FindWithAncestors reads the requested tags plus their parent chains in one
// upward recursive query; UNION terminates cycles and missing parents drop out.
func (r *Repository) FindWithAncestors(ids []uint) ([]model.Tag, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var tags []model.Tag
	err := r.db.Raw(`
		WITH RECURSIVE ancestors(id) AS (
			SELECT tag_id FROM tags WHERE tag_id IN ?
			UNION
			SELECT t.parent_id FROM tags t INNER JOIN ancestors a ON t.tag_id = a.id
			WHERE t.parent_id IS NOT NULL
		)
		SELECT tags.* FROM tags INNER JOIN ancestors ON ancestors.id = tags.tag_id
	`, ids).Scan(&tags).Error
	return tags, err
}

// ListLibraryRows joins each tag with its category name for AI prompt parsing.
func (r *Repository) ListLibraryRows() ([]LibraryRow, error) {
	var rows []LibraryRow
	err := r.db.Model(&model.Tag{}).
		Select("tags.tag_id, tags.tag_name, tag_categories.category_name").
		Joins("JOIN tag_categories ON tag_categories.category_id = tags.category_id").
		Scan(&rows).Error
	return rows, err
}

// CountByCategory returns per-category tag counts in one grouped query.
func (r *Repository) CountByCategory() (map[uint]int64, error) {
	var rows []struct {
		CategoryID uint  `gorm:"column:category_id"`
		Count      int64 `gorm:"column:count"`
	}
	err := r.db.Model(&model.Tag{}).
		Select("category_id, COUNT(*) AS count").
		Group("category_id").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	counts := make(map[uint]int64, len(rows))
	for _, row := range rows {
		counts[row.CategoryID] = row.Count
	}
	return counts, nil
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

// ListTreeRows returns the raw tag rows a tree view indexes; it runs no path
// CTE and leaves category names to the caller.
func (r *Repository) ListTreeRows(categoryID uint) ([]model.Tag, error) {
	q := r.db.Model(&model.Tag{})
	if categoryID > 0 {
		q = q.Where("category_id = ?", categoryID)
	}
	var tags []model.Tag
	err := q.Find(&tags).Error
	return tags, err
}

func (r *Repository) Count() (int64, error) {
	var n int64
	err := r.db.Model(&model.Tag{}).Count(&n).Error
	return n, err
}
