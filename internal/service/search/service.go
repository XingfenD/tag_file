package search

import (
	"fmt"
	"log"

	"github.com/XingfenD/tag_file/internal/model"
	repoSearch "github.com/XingfenD/tag_file/internal/repository/search"
	"github.com/XingfenD/tag_file/internal/service/serr"
	tagSvc "github.com/XingfenD/tag_file/internal/service/tag"
)

// TagGroupReader supplies the default group, applied tags and applied tag
// values for files.
type TagGroupReader interface {
	DefaultGroupIDs(fileIDs []uint) (map[uint]uint, error)
	TagsByGroupIDs(groupIDs []uint) (map[uint][]model.Tag, error)
	FileTagValuesByFileGroup(fileIDs []uint, groupIDByFile map[uint]uint) (map[uint]map[uint][]string, error)
}

type Service struct {
	searchRepo *repoSearch.Repository
	tagSvc     *tagSvc.Service
	groups     TagGroupReader
}

func NewService(searchRepo *repoSearch.Repository, tagSvc *tagSvc.Service, groups TagGroupReader) *Service {
	return &Service{
		searchRepo: searchRepo,
		tagSvc:     tagSvc,
		groups:     groups,
	}
}

type FileWithTags struct {
	File   model.File
	Tags   []model.Tag
	ValMap map[uint][]string
}

// loadTagsForFiles batch-loads default groups and tags for a list of files.
func (s *Service) loadTagsForFiles(files []model.File) ([]FileWithTags, error) {
	fileIDs := make([]uint, len(files))
	for i, f := range files {
		fileIDs[i] = f.FileID
	}

	groupIDs, err := s.groups.DefaultGroupIDs(fileIDs)
	if err != nil {
		return nil, fmt.Errorf("查询默认标签组失败: %w", err)
	}

	groupIDList := make([]uint, 0, len(groupIDs))
	for _, groupID := range groupIDs {
		groupIDList = append(groupIDList, groupID)
	}
	tagsByGroup := map[uint][]model.Tag{}
	if len(groupIDList) > 0 {
		tagsByGroup, err = s.groups.TagsByGroupIDs(groupIDList)
		if err != nil {
			return nil, fmt.Errorf("查询标签失败: %w", err)
		}
	}

	valuesByFile, err := s.groups.FileTagValuesByFileGroup(fileIDs, groupIDs)
	if err != nil {
		log.Printf("[search] loadTagsForFiles: batch tag values: %v", err)
	}

	result := make([]FileWithTags, 0, len(files))
	for _, f := range files {
		groupID, ok := groupIDs[f.FileID]
		if !ok {
			result = append(result, FileWithTags{File: f})
		} else {
			result = append(result, FileWithTags{File: f, Tags: tagsByGroup[groupID], ValMap: valuesByFile[f.FileID]})
		}
	}
	return result, nil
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
	resolved, err := s.compileQuery(query)
	if err != nil {
		return nil, err
	}

	files, err := s.searchRepo.SearchFiles(resolved)
	if err != nil {
		log.Printf("[search] SearchByQuery: %v", err)
		return nil, fmt.Errorf("搜索失败: %w", err)
	}

	return s.loadTagsOrFallback(files, "SearchByQuery"), nil
}

// SearchByQueryPaged executes a structured SearchQuery with SQL-level pagination.
func (s *Service) SearchByQueryPaged(query SearchQuery, offset, limit int) ([]FileWithTags, int64, error) {
	resolved, err := s.compileQuery(query)
	if err != nil {
		return nil, 0, err
	}

	files, total, err := s.searchRepo.SearchFilesPaged(resolved, offset, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("搜索失败: %w", err)
	}
	if total == 0 {
		return nil, 0, nil
	}

	return s.loadTagsOrFallback(files, "SearchByQueryPaged"), total, nil
}

func (s *Service) compileQuery(query SearchQuery) (repoSearch.FilterGroup, error) {
	if err := validateQuery(&query); err != nil {
		return repoSearch.FilterGroup{}, serr.Invalidf("%s", err)
	}
	return s.resolveGroup(query.Logic, query.Conditions)
}

func (s *Service) resolveGroup(logic string, conditions []SearchCondition) (repoSearch.FilterGroup, error) {
	nodes := make([]repoSearch.FilterNode, 0, len(conditions))
	for _, c := range conditions {
		if c.IsGroup() {
			sub, err := s.resolveGroup(c.Logic, c.Conditions)
			if err != nil {
				return repoSearch.FilterGroup{}, err
			}
			nodes = append(nodes, repoSearch.FilterNode{Group: &sub})
			continue
		}
		node, err := s.resolveLeaf(c)
		if err != nil {
			return repoSearch.FilterGroup{}, err
		}
		nodes = append(nodes, node)
	}
	return repoSearch.FilterGroup{Logic: logic, Nodes: nodes}, nil
}

// resolveLeafTagIDs resolves one tag name with its descendants. An unknown name
// returns nil without error so the repository maps it to a constant clause.
func (s *Service) resolveLeafTagIDs(tagName string) ([]uint, error) {
	return s.tagSvc.ResolveNameWithDescendants(tagName)
}

func (s *Service) resolveLeaf(c SearchCondition) (repoSearch.FilterNode, error) {
	switch c.Type {
	case "filename":
		val, _ := c.Value.(string)
		return repoSearch.FilterNode{Type: c.Type, Op: c.Op, StrVal: val}, nil

	case "tag":
		tagName, _ := c.Value.(string)
		tagIDs, err := s.resolveLeafTagIDs(tagName)
		if err != nil {
			return repoSearch.FilterNode{}, err
		}
		return repoSearch.FilterNode{Type: c.Type, Op: c.Op, TagIDs: tagIDs}, nil

	case "tag_value":
		tagIDs, err := s.resolveLeafTagIDs(c.Tag)
		if err != nil {
			return repoSearch.FilterNode{}, err
		}
		val, _ := c.Value.(string)
		return repoSearch.FilterNode{Type: c.Type, Op: c.Op, TagIDs: tagIDs, StrVal: val}, nil

	case "size":
		return repoSearch.FilterNode{Type: c.Type, Op: c.Op, IntVal: toInt64(c.Value)}, nil

	case "ext":
		exts := toStringSlice(c.Value)
		if len(exts) == 0 {
			return repoSearch.FilterNode{}, serr.Invalidf("扩展名条件需要至少一个扩展名")
		}
		return repoSearch.FilterNode{Type: c.Type, Op: c.Op, StrSlice: exts}, nil

	case "date":
		dateStr, _ := c.Value.(string)
		t, err := parseDate(dateStr)
		if err != nil {
			return repoSearch.FilterNode{}, serr.Invalidf("%s", err)
		}
		return repoSearch.FilterNode{Type: c.Type, Op: c.Op, TimeVal: t}, nil
	}

	return repoSearch.FilterNode{}, serr.Invalidf("无法构建搜索条件: type=%s op=%s", c.Type, c.Op)
}
