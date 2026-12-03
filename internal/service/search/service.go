package search

import (
	"fmt"
	"log"

	"github.com/XingfenD/tag_file/internal/model"
	repoSearch "github.com/XingfenD/tag_file/internal/repository/search"
	repoTag "github.com/XingfenD/tag_file/internal/repository/tag"
	repoTagGroup "github.com/XingfenD/tag_file/internal/repository/taggroup"
)

type Service struct {
	searchRepo   *repoSearch.Repository
	tagRepo      *repoTag.Repository
	tagGroupRepo *repoTagGroup.Repository
}

func NewService(searchRepo *repoSearch.Repository, tagRepo *repoTag.Repository, tagGroupRepo *repoTagGroup.Repository) *Service {
	return &Service{
		searchRepo:   searchRepo,
		tagRepo:      tagRepo,
		tagGroupRepo: tagGroupRepo,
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

func (s *Service) compileQuery(query SearchQuery) (repoSearch.FilterGroup, error) {
	if err := validateQuery(&query); err != nil {
		return repoSearch.FilterGroup{}, err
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
			return repoSearch.FilterNode{}, fmt.Errorf("扩展名条件需要至少一个扩展名")
		}
		return repoSearch.FilterNode{Type: c.Type, Op: c.Op, StrSlice: exts}, nil

	case "date":
		dateStr, _ := c.Value.(string)
		t, err := parseDate(dateStr)
		if err != nil {
			return repoSearch.FilterNode{}, err
		}
		return repoSearch.FilterNode{Type: c.Type, Op: c.Op, TimeVal: t}, nil
	}

	return repoSearch.FilterNode{}, fmt.Errorf("无法构建搜索条件: type=%s op=%s", c.Type, c.Op)
}
