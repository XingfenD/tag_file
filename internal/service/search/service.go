package search

import (
	"fmt"
	"log"
	"strings"

	"github.com/XingfenD/tag_file/internal/model"
	repoTag "github.com/XingfenD/tag_file/internal/repository/tag"
	repoTagGroup "github.com/XingfenD/tag_file/internal/repository/taggroup"
	"gorm.io/gorm"
)

type Service struct {
	tagRepo      *repoTag.Repository
	tagGroupRepo *repoTagGroup.Repository
	db           *gorm.DB
}

func NewService(tagRepo *repoTag.Repository, tagGroupRepo *repoTagGroup.Repository, db *gorm.DB) *Service {
	return &Service{
		tagRepo:      tagRepo,
		tagGroupRepo: tagGroupRepo,
		db:           db,
	}
}

type FileWithTags struct {
	File model.File
	Tags []model.Tag
}

type tagPair struct {
	groupID uint
	tags    []model.Tag
}

func (s *Service) loadTagsOrFallback(files []model.File, op string) []FileWithTags {
	result, err := s.loadTagsForFiles(files)
	if err != nil {
		log.Printf("[search] %s: load tags: %v", op, err)
		result = make([]FileWithTags, len(files))
		for i, f := range files {
			result[i] = FileWithTags{File: f}
		}
	}
	return result
}

// SearchByQuery executes a structured SearchQuery and returns files with tags.
func (s *Service) SearchByQuery(query SearchQuery) ([]FileWithTags, error) {
	if err := validateQuery(&query); err != nil {
		return nil, err
	}

	db, err := s.buildSearchQuery(query)
	if err != nil {
		return nil, err
	}
	var files []model.File
	if err := db.Order("file_path").Find(&files).Error; err != nil {
		log.Printf("[search] SearchByQuery: %v", err)
		return nil, fmt.Errorf("搜索失败: %w", err)
	}

	return s.loadTagsOrFallback(files, "SearchByQuery"), nil
}

// SearchByQueryPaged executes a structured SearchQuery with SQL-level pagination.
// Returns the paginated files with tags and the total count.
func (s *Service) SearchByQueryPaged(query SearchQuery, offset, limit int) ([]FileWithTags, int64, error) {
	if err := validateQuery(&query); err != nil {
		return nil, 0, err
	}

	db, err := s.buildSearchQuery(query)
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if err := db.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("搜索计数失败: %w", err)
	}
	if total == 0 {
		return nil, 0, nil
	}

	var files []model.File
	if err := db.Session(&gorm.Session{}).Order("file_path").Offset(offset).Limit(limit).Find(&files).Error; err != nil {
		return nil, 0, fmt.Errorf("搜索失败: %w", err)
	}

	return s.loadTagsOrFallback(files, "SearchByQueryPaged"), total, nil
}

// loadTagsForFiles batch-loads default groups and tags for a list of files.
func (s *Service) loadTagsForFiles(files []model.File) ([]FileWithTags, error) {
	fileIDs := make([]uint, len(files))
	for i, f := range files {
		fileIDs[i] = f.FileID
	}

	groupMap := make(map[uint]*tagPair)
	if len(fileIDs) > 0 {
		groups, err := s.tagGroupRepo.FindDefaultGroupsBatch(fileIDs)
		if err != nil {
			return nil, fmt.Errorf("查询默认标签组失败: %w", err)
		}
		groupIDs := make([]uint, 0, len(groups))
		for i := range groups {
			groupIDs = append(groupIDs, groups[i].GroupID)
			groupMap[groups[i].FileID] = &tagPair{groupID: groups[i].GroupID}
		}

		if len(groupIDs) > 0 {
			tagsByGroup, err := s.tagGroupRepo.TagsByGroupIDs(groupIDs)
			if err != nil {
				return nil, fmt.Errorf("查询标签失败: %w", err)
			}
			for _, p := range groupMap {
				p.tags = tagsByGroup[p.groupID]
			}
		}
	}

	result := make([]FileWithTags, 0, len(files))
	for _, f := range files {
		p := groupMap[f.FileID]
		if p == nil {
			result = append(result, FileWithTags{File: f})
		} else {
			result = append(result, FileWithTags{File: f, Tags: p.tags})
		}
	}
	return result, nil
}

// buildSearchQuery recursively builds a GORM query from a SearchQuery.
func (s *Service) buildSearchQuery(q SearchQuery) (*gorm.DB, error) {
	db := s.db.Model(&model.File{})
	return s.applyConditions(db, q.Logic, q.Conditions)
}

func (s *Service) applyConditions(db *gorm.DB, logic string, conditions []SearchCondition) (*gorm.DB, error) {
	if len(conditions) == 0 {
		return db, nil
	}

	var clauses []*gorm.DB
	for _, c := range conditions {
		if c.IsGroup() {
			sub, err := s.applyConditions(s.db.Model(&model.File{}), c.Logic, c.Conditions)
			if err != nil {
				return nil, err
			}
			clauses = append(clauses, sub)
		} else {
			clause, err := s.buildLeafCondition(c)
			if err != nil {
				return nil, err
			}
			clauses = append(clauses, clause)
		}
	}

	if len(clauses) == 0 {
		return db, nil
	}

	if logic == "or" {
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

// resolveLeafTagIDs resolves one tag name with its descendants. A name that
// matches nothing is not an error here; the caller decides what an empty set
// means for its operator.
func (s *Service) resolveLeafTagIDs(tagName string) ([]uint, error) {
	tags, err := s.tagRepo.FindByNames([]string{tagName})
	if err != nil {
		return nil, fmt.Errorf("查询标签失败: %w", err)
	}
	if len(tags) == 0 {
		return nil, nil
	}
	ids := make([]uint, len(tags))
	for i, t := range tags {
		ids[i] = t.TagID
	}
	return s.tagRepo.GetDescendantIDsMulti(ids)
}

// tagAbsenceClause expresses a tag operand that resolves to no tag at all:
// requiring it can match no file, and excluding it excludes none.
func tagAbsenceClause(db *gorm.DB, op string) *gorm.DB {
	if op == "has" {
		return db.Where("1 = 0")
	}
	return db.Where("1 = 1")
}

// buildLeafCondition returns nil only together with an error, so a condition
// can never be dropped from the query unnoticed.
func (s *Service) buildLeafCondition(c SearchCondition) (*gorm.DB, error) {
	db := s.db.Model(&model.File{})

	switch c.Type {
	case "filename":
		val, _ := c.Value.(string)
		switch c.Op {
		case "contains":
			return db.Where("file_name LIKE ? ESCAPE '\\'", "%"+escapeLike(val)+"%"), nil
		case "not_contains":
			return db.Where("file_name NOT LIKE ? ESCAPE '\\'", "%"+escapeLike(val)+"%"), nil
		case "equals":
			return db.Where("file_name = ?", val), nil
		}

	case "tag":
		tagName, _ := c.Value.(string)
		tagIDs, err := s.resolveLeafTagIDs(tagName)
		if err != nil {
			return nil, err
		}
		switch c.Op {
		case "has", "not_has":
			if len(tagIDs) == 0 {
				return tagAbsenceClause(db, c.Op), nil
			}
			sub := s.db.Table("tag_group_tags").Select("DISTINCT file_id").Where("tag_id IN ?", tagIDs)
			if c.Op == "has" {
				return db.Where("file_id IN (?)", sub), nil
			}
			return db.Where("file_id NOT IN (?)", sub), nil
		}

	case "tag_value":
		tagIDs, err := s.resolveLeafTagIDs(c.Tag)
		if err != nil {
			return nil, err
		}
		switch c.Op {
		case "has", "not_has":
			if len(tagIDs) == 0 {
				return tagAbsenceClause(db, c.Op), nil
			}
			val, _ := c.Value.(string)
			sub := s.db.Table("tag_group_tags").Select("DISTINCT file_id").
				Where("tag_id IN ? AND tag_value = ?", tagIDs, val)
			if c.Op == "has" {
				return db.Where("file_id IN (?)", sub), nil
			}
			return db.Where("file_id NOT IN (?)", sub), nil
		}

	case "size":
		val := toInt64(c.Value)
		switch c.Op {
		case "gt":
			return db.Where("file_size > ?", val), nil
		case "gte":
			return db.Where("file_size >= ?", val), nil
		case "lt":
			return db.Where("file_size < ?", val), nil
		case "lte":
			return db.Where("file_size <= ?", val), nil
		}

	case "ext":
		switch c.Op {
		case "in", "not_in":
			exts := toStringSlice(c.Value)
			if len(exts) == 0 {
				return nil, fmt.Errorf("扩展名条件需要至少一个扩展名")
			}
			var likes []string
			var args []any
			for _, ext := range exts {
				ext = strings.ToLower(strings.TrimPrefix(ext, "."))
				likes = append(likes, "LOWER(file_name) LIKE ? ESCAPE '\\'")
				args = append(args, "%."+escapeLike(ext))
			}
			expr := strings.Join(likes, " OR ")
			if c.Op == "in" {
				return db.Where("("+expr+")", args...), nil
			}
			return db.Where("NOT ("+expr+")", args...), nil
		}

	case "date":
		dateStr, _ := c.Value.(string)
		t, err := parseDate(dateStr)
		if err != nil {
			return nil, err
		}
		switch c.Op {
		case "gt":
			return db.Where("updated_at > ?", t), nil
		case "gte":
			return db.Where("updated_at >= ?", t), nil
		case "lt":
			return db.Where("updated_at < ?", t), nil
		case "lte":
			return db.Where("updated_at <= ?", t), nil
		}
	}

	return nil, fmt.Errorf("无法构建搜索条件: type=%s op=%s", c.Type, c.Op)
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
