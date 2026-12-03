package tag

import (
	"errors"

	"github.com/XingfenD/tag_file/internal/model"
	"gorm.io/gorm"
)

type FindOperation struct {
	repo         *Repository
	id           *uint
	name         *string
	catID        *uint
	pID          *uint
	filterParent bool
	preload      []string
}

func (r *Repository) FindByIDs(ids []uint) ([]model.Tag, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var tags []model.Tag
	err := r.db.Where("tag_id IN (?)", ids).Find(&tags).Error
	return tags, err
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

func (op *FindOperation) ByID(id uint) *FindOperation {
	op.id = &id
	return op
}

func (op *FindOperation) ByName(name string) *FindOperation {
	op.name = &name
	return op
}

func (op *FindOperation) ByCategory(catID uint) *FindOperation {
	op.catID = &catID
	return op
}

func (op *FindOperation) ByParent(parentID *uint) *FindOperation {
	op.pID = parentID
	op.filterParent = true
	return op
}

func (op *FindOperation) Preload(rel string) *FindOperation {
	op.preload = append(op.preload, rel)
	return op
}

func (op *FindOperation) Exec() (*model.Tag, error) {
	if op.id == nil {
		return nil, errors.New("FindByID: ID 未设置")
	}
	var tag model.Tag
	q := op.repo.db
	for _, p := range op.preload {
		q = q.Preload(p)
	}
	err := q.First(&tag, *op.id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &tag, err
}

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

func (op *ListOperation) Exec() ([]model.Tag, int64, error) {
	cq := op.repo.db.Model(&model.Tag{})
	if op.catID > 0 {
		cq = cq.Where("category_id = ?", op.catID)
	}
	var total int64
	if err := cq.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	q := op.repo.db
	if !op.plain {
		q = q.Preload("Category")
	}
	if op.catID > 0 {
		q = q.Where("category_id = ?", op.catID)
	}
	q = q.Order("tag_id")
	if op.limit > 0 {
		q = q.Offset(op.offset).Limit(op.limit)
	}
	var tags []model.Tag
	err := q.Find(&tags).Error
	return tags, total, err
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
	var total int64
	if err := op.repo.db.Model(&model.Tag{}).Where("tag_name LIKE ?", pattern).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var tags []model.Tag
	q := op.repo.db.Preload("Category").Where("tag_name LIKE ?", pattern).Order("tag_id")
	if op.limit > 0 {
		q = q.Offset(op.offset).Limit(op.limit)
	}
	err := q.Find(&tags).Error
	return tags, total, err
}

// GetDescendantIDs uses a recursive CTE to find all descendant tag IDs (including the root).
func (r *Repository) GetDescendantIDs(tagID uint) ([]uint, error) {
	return r.GetDescendantIDsMulti([]uint{tagID})
}

// GetDescendantIDsMultiMap returns a map of tagID -> []descendantIDs for each input tag ID.
func (r *Repository) GetDescendantIDsMultiMap(tagIDs []uint) (map[uint][]uint, error) {
	if len(tagIDs) == 0 {
		return nil, nil
	}
	type row struct {
		RootID uint `gorm:"column:root_id"`
		TagID  uint `gorm:"column:tag_id"`
	}
	var rows []row
	err := r.db.Raw(`
		WITH RECURSIVE descendants(root_id, tag_id) AS (
			SELECT tag_id, tag_id FROM tags WHERE tag_id IN ?
			UNION ALL
			SELECT d.root_id, t.tag_id FROM tags t INNER JOIN descendants d ON t.parent_id = d.tag_id
		)
		SELECT root_id, tag_id FROM descendants
	`, tagIDs).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	m := make(map[uint][]uint)
	for _, r := range rows {
		m[r.RootID] = append(m[r.RootID], r.TagID)
	}
	return m, nil
}

// GetDescendantIDsMulti uses a recursive CTE for multiple root tag IDs.
func (r *Repository) GetDescendantIDsMulti(tagIDs []uint) ([]uint, error) {
	if len(tagIDs) == 0 {
		return nil, nil
	}
	var ids []uint
	err := r.db.Raw(`
		WITH RECURSIVE descendants(id) AS (
			SELECT tag_id FROM tags WHERE tag_id IN ?
			UNION ALL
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

// Count returns the number of tag rows.
func (r *Repository) Count() (int64, error) {
	var n int64
	err := r.db.Model(&model.Tag{}).Count(&n).Error
	return n, err
}
