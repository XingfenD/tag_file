package search

import (
	"fmt"
	"strings"
	"time"

	"github.com/XingfenD/tag_file/internal/model"
	"gorm.io/gorm"
)

// FilterGroup is a resolved boolean tree ready for SQL translation.
type FilterGroup struct {
	Logic string // "and" / "or"
	Nodes []FilterNode
}

// FilterNode is either a nested Group or one resolved leaf predicate.
type FilterNode struct {
	Group *FilterGroup

	Type     string // filename, tag, tag_value, size, ext, date
	Op       string
	StrVal   string
	IntVal   int64
	TimeVal  time.Time
	StrSlice []string
	TagIDs   []uint
}

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// SearchFiles executes a resolved FilterGroup and returns all matching files ordered by path.
func (r *Repository) SearchFiles(root FilterGroup) ([]model.File, error) {
	q, err := r.applyGroup(r.db.Model(&model.File{}), root)
	if err != nil {
		return nil, err
	}
	var files []model.File
	if err := q.Order("file_path").Find(&files).Error; err != nil {
		return nil, err
	}
	return files, nil
}

// SearchFilesPaged executes a resolved FilterGroup with SQL-level pagination.
func (r *Repository) SearchFilesPaged(root FilterGroup, offset, limit int) ([]model.File, int64, error) {
	q, err := r.applyGroup(r.db.Model(&model.File{}), root)
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if err := q.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return nil, 0, nil
	}
	var files []model.File
	if err := q.Session(&gorm.Session{}).Order("file_path").Offset(offset).Limit(limit).Find(&files).Error; err != nil {
		return nil, 0, err
	}
	return files, total, nil
}

func (r *Repository) applyGroup(db *gorm.DB, g FilterGroup) (*gorm.DB, error) {
	if len(g.Nodes) == 0 {
		return db, nil
	}

	clauses := make([]*gorm.DB, 0, len(g.Nodes))
	for _, n := range g.Nodes {
		if n.Group != nil {
			sub, err := r.applyGroup(r.db.Model(&model.File{}), *n.Group)
			if err != nil {
				return nil, err
			}
			clauses = append(clauses, sub)
			continue
		}
		clause, err := r.buildLeaf(n)
		if err != nil {
			return nil, err
		}
		clauses = append(clauses, clause)
	}

	if g.Logic == "or" {
		expr := clauses[0]
		for i := 1; i < len(clauses); i++ {
			expr = expr.Or(clauses[i])
		}
		return db.Where(expr), nil
	}
	for _, clause := range clauses {
		db = db.Where(clause)
	}
	return db, nil
}

func (r *Repository) buildLeaf(n FilterNode) (*gorm.DB, error) {
	db := r.db.Model(&model.File{})

	switch n.Type {
	case "filename":
		switch n.Op {
		case "contains":
			return db.Where("file_name LIKE ? ESCAPE '\\'", "%"+escapeLike(n.StrVal)+"%"), nil
		case "not_contains":
			return db.Where("file_name NOT LIKE ? ESCAPE '\\'", "%"+escapeLike(n.StrVal)+"%"), nil
		case "equals":
			return db.Where("file_name = ?", n.StrVal), nil
		}

	case "tag":
		switch n.Op {
		case "has", "not_has":
			if len(n.TagIDs) == 0 {
				return tagAbsenceClause(db, n.Op), nil
			}
			sub := r.db.Table("tag_group_tags").Select("DISTINCT file_id").Where("tag_id IN ?", n.TagIDs)
			if n.Op == "has" {
				return db.Where("file_id IN (?)", sub), nil
			}
			return db.Where("file_id NOT IN (?)", sub), nil
		}

	case "tag_value":
		switch n.Op {
		case "has", "not_has":
			if len(n.TagIDs) == 0 {
				return tagAbsenceClause(db, n.Op), nil
			}
			sub := r.db.Table("tag_group_tags").Select("DISTINCT file_id").
				Where("tag_id IN ? AND tag_value = ?", n.TagIDs, n.StrVal)
			if n.Op == "has" {
				return db.Where("file_id IN (?)", sub), nil
			}
			return db.Where("file_id NOT IN (?)", sub), nil
		}

	case "size":
		switch n.Op {
		case "gt":
			return db.Where("file_size > ?", n.IntVal), nil
		case "gte":
			return db.Where("file_size >= ?", n.IntVal), nil
		case "lt":
			return db.Where("file_size < ?", n.IntVal), nil
		case "lte":
			return db.Where("file_size <= ?", n.IntVal), nil
		}

	case "ext":
		switch n.Op {
		case "in", "not_in":
			if len(n.StrSlice) == 0 {
				return nil, fmt.Errorf("扩展名条件需要至少一个扩展名")
			}
			likes := make([]string, 0, len(n.StrSlice))
			args := make([]any, 0, len(n.StrSlice))
			for _, ext := range n.StrSlice {
				ext = strings.ToLower(strings.TrimPrefix(ext, "."))
				likes = append(likes, "LOWER(file_name) LIKE ? ESCAPE '\\'")
				args = append(args, "%."+escapeLike(ext))
			}
			expr := strings.Join(likes, " OR ")
			if n.Op == "in" {
				return db.Where("("+expr+")", args...), nil
			}
			return db.Where("NOT ("+expr+")", args...), nil
		}

	case "date":
		switch n.Op {
		case "gt":
			return db.Where("updated_at > ?", n.TimeVal), nil
		case "gte":
			return db.Where("updated_at >= ?", n.TimeVal), nil
		case "lt":
			return db.Where("updated_at < ?", n.TimeVal), nil
		case "lte":
			return db.Where("updated_at <= ?", n.TimeVal), nil
		}
	}

	return nil, fmt.Errorf("无法构建搜索条件: type=%s op=%s", n.Type, n.Op)
}

// tagAbsenceClause maps an unresolved tag set onto a tautology or contradiction
// so empty tagIDs never drop the predicate from the WHERE clause.
func tagAbsenceClause(db *gorm.DB, op string) *gorm.DB {
	if op == "has" {
		return db.Where("1 = 0")
	}
	return db.Where("1 = 1")
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
