package search

import (
	"fmt"
	"strings"
	"time"

	"github.com/XingfenD/tag_file/internal/model"
	sharedrepo "github.com/XingfenD/tag_file/internal/repository/repo"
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
	return sharedrepo.Page[model.File](
		q.Session(&gorm.Session{}), q.Session(&gorm.Session{}), "file_path", offset, limit)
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
			return db.Where("file_name LIKE ? ESCAPE '\\'", "%"+sharedrepo.EscapeLike(n.StrVal)+"%"), nil
		case "not_contains":
			return db.Where("file_name NOT LIKE ? ESCAPE '\\'", "%"+sharedrepo.EscapeLike(n.StrVal)+"%"), nil
		case "equals":
			return db.Where("file_name = ?", n.StrVal), nil
		}

	case "tag", "tag_value":
		if n.Op != "has" && n.Op != "not_has" {
			break
		}
		if len(n.TagIDs) == 0 {
			return tagAbsenceClause(db, n.Op), nil
		}
		sub := r.db.Table("tag_group_tags").Select("DISTINCT file_id").Where("tag_id IN ?", n.TagIDs)
		if n.Type == "tag_value" {
			sub = sub.Where("tag_value = ?", n.StrVal)
		}
		if n.Op == "has" {
			return db.Where("file_id IN (?)", sub), nil
		}
		return db.Where("file_id NOT IN (?)", sub), nil

	case "size":
		return comparisonClause(db, "file_size", n.Op, n.IntVal)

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
				args = append(args, "%."+sharedrepo.EscapeLike(ext))
			}
			expr := strings.Join(likes, " OR ")
			if n.Op == "in" {
				return db.Where("("+expr+")", args...), nil
			}
			return db.Where("NOT ("+expr+")", args...), nil
		}

	case "date":
		return comparisonClause(db, "updated_at", n.Op, n.TimeVal)
	}

	return nil, fmt.Errorf("无法构建搜索条件: type=%s op=%s", n.Type, n.Op)
}

// comparisonOps are the shared numeric/time operators; the column name is the
// only caller parameter that selects the SQL identifier, so it must stay a
// constant from call sites, never user input.
var comparisonOps = map[string]string{
	"gt":  ">",
	"gte": ">=",
	"lt":  "<",
	"lte": "<=",
}

func comparisonClause(db *gorm.DB, column, op string, val any) (*gorm.DB, error) {
	sqlOp, ok := comparisonOps[op]
	if !ok {
		return nil, fmt.Errorf("无法构建搜索条件: op=%s", op)
	}
	return db.Where(column+" "+sqlOp+" ?", val), nil
}

// tagAbsenceClause maps an unresolved tag set onto a tautology or contradiction
// so empty tagIDs never drop the predicate from the WHERE clause.
func tagAbsenceClause(db *gorm.DB, op string) *gorm.DB {
	if op == "has" {
		return db.Where("1 = 0")
	}
	return db.Where("1 = 1")
}
