package tag

import (
	"fmt"
	"log"

	"github.com/XingfenD/tag_file/internal/model"
	repoCategory "github.com/XingfenD/tag_file/internal/repository/category"
	repoTag "github.com/XingfenD/tag_file/internal/repository/tag"
	"github.com/XingfenD/tag_file/internal/service/serr"
	"gorm.io/gorm"
)

type Service struct {
	tagRepo      *repoTag.Repository
	categoryRepo *repoCategory.Repository
}

func NewService(tagRepo *repoTag.Repository, categoryRepo *repoCategory.Repository) *Service {
	return &Service{
		tagRepo:      tagRepo,
		categoryRepo: categoryRepo,
	}
}

// WithTx returns the same service bound to tx, so a caller that already owns a
// transaction (the review gate) creates tags inside it.
func (s *Service) WithTx(tx *gorm.DB) *Service {
	clone := *s
	clone.tagRepo = s.tagRepo.WithTx(tx)
	clone.categoryRepo = s.categoryRepo.WithTx(tx)
	return &clone
}

// AddTag addresses a category by name; callers that already hold the id use
// AddTagByCategoryID and skip the lookup.
func (s *Service) AddTag(categoryName string, tagName string, description string, parentTagName string) (*model.Tag, error) {
	category, err := s.categoryRepo.Find().ByName(categoryName).Exec()
	if err != nil {
		log.Printf("[tag] AddTag: find category: %v", err)
		return nil, fmt.Errorf("查询分类项失败: %w", err)
	}
	if category == nil {
		return nil, serr.NotFoundf("分类项 '%s' 不存在，请先创建分类项", categoryName)
	}
	return s.AddTagByCategoryID(category.CategoryID, tagName, description, parentTagName)
}

// AddTagByCategoryID creates one tag under the given category, enforcing the
// same uniqueness rule as AddTag: a root's name is global, a nested tag's name
// is scoped to its parent.
func (s *Service) AddTagByCategoryID(categoryID uint, tagName string, description string, parentTagName string) (*model.Tag, error) {
	var parentID *uint
	if parentTagName != "" {
		parents, err := s.tagRepo.Find().ByNameAndCategory(parentTagName, categoryID).All()
		if err != nil {
			log.Printf("[tag] AddTag: find parent: %v", err)
			return nil, fmt.Errorf("查询父标签失败: %w", err)
		}
		if len(parents) == 0 {
			return nil, serr.NotFoundf("父标签 '%s' 不存在", parentTagName)
		}
		parentID = &parents[0].TagID
	}

	existing, err := s.tagRepo.Find().ByParentAndName(parentID, tagName).All()
	if err != nil {
		log.Printf("[tag] AddTag: check dup: %v", err)
		return nil, fmt.Errorf("查询标签失败: %w", err)
	}
	if len(existing) > 0 {
		return nil, serr.Conflictf("标签 '%s' 在此层级已存在", tagName)
	}

	tag, err := s.tagRepo.Create().SetName(tagName).SetCategoryID(categoryID).SetParentID(parentID).SetDescription(description).Exec()
	if err != nil {
		log.Printf("[tag] AddTag: create: %v", err)
		return nil, fmt.Errorf("创建标签失败: %w", err)
	}
	return tag, nil
}

// FindByCategoryAndName returns the tag of that name inside the category, or
// nil when it does not exist.
func (s *Service) FindByCategoryAndName(categoryID uint, tagName string) (*model.Tag, error) {
	tags, err := s.tagRepo.Find().ByNameAndCategory(tagName, categoryID).All()
	if err != nil {
		log.Printf("[tag] FindByCategoryAndName: %v", err)
		return nil, fmt.Errorf("查询标签失败: %w", err)
	}
	if len(tags) == 0 {
		return nil, nil
	}
	return &tags[0], nil
}

// FindByCategoryNameAndName returns the tag of that name inside the category of
// that name in one query, for callers that hold names rather than ids.
func (s *Service) FindByCategoryNameAndName(categoryName, tagName string) (*model.Tag, error) {
	tag, err := s.tagRepo.FindByCategoryName(categoryName, tagName)
	if err != nil {
		log.Printf("[tag] FindByCategoryNameAndName: %v", err)
		return nil, fmt.Errorf("查询标签失败: %w", err)
	}
	return tag, nil
}

func (s *Service) RemoveTag(tagName string) (int64, error) {
	count, err := s.tagRepo.Delete().ByName(tagName).ExecCount()
	if err != nil {
		log.Printf("[tag] RemoveTag: %v", err)
		return 0, fmt.Errorf("删除标签失败: %w", err)
	}
	if count == 0 {
		return 0, serr.NotFoundf("标签 '%s' 不存在", tagName)
	}
	return count, nil
}

// ListTags lists tags, optionally narrowed to one category name. The Category
// relation is loaded because the CLI prints the category name;
// ListTagsByCategoryID stays plain for the WebUI, which addresses categories
// by id.
func (s *Service) ListTags(categoryName string, offset, limit int) ([]model.Tag, int64, error) {
	categoryID := uint(0)
	if categoryName != "" {
		category, err := s.categoryRepo.Find().ByName(categoryName).Exec()
		if err != nil {
			log.Printf("[tag] ListTags: find category: %v", err)
			return nil, 0, fmt.Errorf("查询分类项失败: %w", err)
		}
		if category == nil {
			return nil, 0, serr.NotFoundf("分类项 '%s' 不存在", categoryName)
		}
		categoryID = category.CategoryID
	}
	op := s.tagRepo.List().Offset(offset).Limit(limit)
	if categoryID > 0 {
		op = op.ByCategory(categoryID)
	}
	list, total, err := op.Exec()
	if err != nil {
		log.Printf("[tag] ListTags: %v", err)
		return nil, 0, fmt.Errorf("查询标签失败: %w", err)
	}
	return list, total, nil
}

// ListTagsByCategoryID lists one category's tags; 0 means every category.
func (s *Service) ListTagsByCategoryID(categoryID uint, offset, limit int) ([]model.Tag, int64, error) {
	return s.listTags(categoryID, offset, limit)
}

func (s *Service) listTags(categoryID uint, offset, limit int) ([]model.Tag, int64, error) {
	op := s.tagRepo.List().Offset(offset).Limit(limit).Plain()
	if categoryID > 0 {
		op = op.ByCategory(categoryID)
	}
	list, total, err := op.Exec()
	if err != nil {
		log.Printf("[tag] listTags: %v", err)
		return nil, 0, fmt.Errorf("查询标签失败: %w", err)
	}
	return list, total, nil
}

func (s *Service) UpdateTag(tagID uint, newName string, newDescription string, newParentTagName *string) (*model.Tag, error) {
	tag, err := s.tagRepo.Find().Preload("Category").ByID(tagID).Exec()
	if err != nil {
		log.Printf("[tag] UpdateTag: find: %v", err)
		return nil, fmt.Errorf("查询标签失败: %w", err)
	}
	if tag == nil {
		return nil, serr.NotFoundf("标签 ID %d 不存在", tagID)
	}

	if newName != "" && newName != tag.TagName {
		tag.TagName = newName
	}

	parentChanged := false
	if newParentTagName != nil {
		if tag.ParentID != nil {
			oldParent, _ := s.tagRepo.Find().ByID(*tag.ParentID).Exec()
			if oldParent != nil && oldParent.TagName == *newParentTagName {
				newParentTagName = nil
			}
		}
		if newParentTagName != nil && *newParentTagName == "" {
			tag.ParentID = nil
			parentChanged = true
			newParentTagName = nil
		}
	}
	if newParentTagName != nil {
		parents, err := s.tagRepo.Find().Preload("Category").ByName(*newParentTagName).All()
		if err != nil {
			log.Printf("[tag] UpdateTag: find parent: %v", err)
			return nil, fmt.Errorf("查询父标签失败: %w", err)
		}
		if len(parents) == 0 {
			return nil, serr.NotFoundf("父标签 '%s' 不存在", *newParentTagName)
		}
		var parent *model.Tag
		for i := range parents {
			if parents[i].CategoryID == tag.CategoryID {
				parent = &parents[i]
				break
			}
		}
		if parent == nil {
			return nil, fmt.Errorf("不能跨分类移动标签（'%s' 属于 '%s'，当前标签属于 '%s'）", *newParentTagName, parents[0].Category.CategoryName, tag.Category.CategoryName)
		}
		if parent.TagID == tagID {
			return nil, fmt.Errorf("不能将自己设为父标签")
		}
		descIDs, err := s.tagRepo.GetDescendantIDs(tagID)
		if err != nil {
			log.Printf("[tag] UpdateTag: find descendants: %v", err)
			return nil, fmt.Errorf("查询子孙标签失败: %w", err)
		}
		for _, id := range descIDs {
			if id == parent.TagID {
				return nil, fmt.Errorf("不能将子孙标签设为父标签（循环引用）")
			}
		}
		tag.ParentID = &parent.TagID
		parentChanged = true
	}

	if newDescription != "" {
		tag.Description = newDescription
	}

	if newName != "" || parentChanged {
		checkName := tag.TagName
		if newName != "" {
			checkName = newName
		}
		existing, err := s.tagRepo.Find().ByParentAndName(tag.ParentID, checkName).All()
		if err != nil {
			log.Printf("[tag] UpdateTag: check dup: %v", err)
			return nil, fmt.Errorf("查询标签失败: %w", err)
		}
		for _, t := range existing {
			if t.TagID != tagID {
				return nil, serr.Conflictf("标签 '%s' 在此层级已存在", checkName)
			}
		}
	}

	if err := s.tagRepo.Update(tag).SetName(tag.TagName).SetDescription(tag.Description).SetParentID(tag.ParentID).Exec(); err != nil {
		log.Printf("[tag] UpdateTag: save: %v", err)
		return nil, fmt.Errorf("更新标签失败: %w", err)
	}
	return tag, nil
}

func (s *Service) ListTagTree(categoryName string) ([]TagTreeNode, error) {
	allTags, _, err := s.ListTags(categoryName, 0, 0)
	if err != nil {
		return nil, err
	}

	// Build parent→children map in one pass, no more DB calls
	childrenMap := make(map[uint][]model.Tag)
	var roots []model.Tag
	for i := range allTags {
		t := allTags[i]
		if t.ParentID != nil {
			childrenMap[*t.ParentID] = append(childrenMap[*t.ParentID], t)
		} else {
			roots = append(roots, t)
		}
	}

	nodes := make([]TagTreeNode, 0, len(roots))
	for _, root := range roots {
		nodes = append(nodes, s.buildTreeNodeFromMap(root, childrenMap))
	}
	return nodes, nil
}

type TagTreeNode struct {
	Tag      model.Tag
	Children []TagTreeNode
}

func (s *Service) buildTreeNodeFromMap(tag model.Tag, childrenMap map[uint][]model.Tag) TagTreeNode {
	node := TagTreeNode{Tag: tag}
	children := childrenMap[tag.TagID]
	for _, child := range children {
		node.Children = append(node.Children, s.buildTreeNodeFromMap(child, childrenMap))
	}
	return node
}

func (s *Service) GetDescendantIDs(tagName string) ([]uint, error) {
	tags, err := s.tagRepo.Find().ByName(tagName).All()
	if err != nil {
		return nil, fmt.Errorf("查询标签失败: %w", err)
	}
	if len(tags) == 0 {
		return nil, serr.NotFoundf("标签 '%s' 不存在", tagName)
	}

	tagIDs := make([]uint, len(tags))
	for i, t := range tags {
		tagIDs[i] = t.TagID
	}
	return s.tagRepo.GetDescendantIDsMulti(tagIDs)
}

func (s *Service) RemoveTagByID(id uint) error {
	return s.tagRepo.Delete().ByID(id).Exec()
}

func (s *Service) FindByIDs(ids []uint) ([]model.Tag, error) {
	return s.tagRepo.FindByIDs(ids)
}

func (s *Service) FindByID(id uint) (*model.Tag, error) {
	return s.tagRepo.Find().ByID(id).Exec()
}

func (s *Service) SearchTags(keyword string, offset, limit int) ([]model.Tag, int64, error) {
	if keyword == "" {
		return nil, 0, fmt.Errorf("搜索关键词不能为空")
	}
	return s.tagRepo.Search().ByName(keyword).Offset(offset).Limit(limit).Exec()
}

func (s *Service) AddTagValue(tagName string, value string) (*model.TagValue, error) {
	tags, err := s.tagRepo.Find().ByName(tagName).All()
	if err != nil {
		log.Printf("[tag] AddTagValue: find tag: %v", err)
		return nil, fmt.Errorf("查询标签失败: %w", err)
	}
	if len(tags) == 0 {
		return nil, serr.NotFoundf("标签 '%s' 不存在", tagName)
	}
	tag := tags[0]

	existing, err := s.tagRepo.FindValueByName(tag.TagID, value)
	if err != nil {
		log.Printf("[tag] AddTagValue: check dup: %v", err)
		return nil, fmt.Errorf("查询标签值失败: %w", err)
	}
	if existing != nil {
		return nil, serr.Conflictf("标签值 '%s' 已存在", value)
	}

	val := &model.TagValue{TagID: tag.TagID, Value: value}
	if err := s.tagRepo.CreateValue(val); err != nil {
		log.Printf("[tag] AddTagValue: create: %v", err)
		return nil, fmt.Errorf("创建标签值失败: %w", err)
	}
	return val, nil
}

func (s *Service) RemoveTagValue(tagName string, value string) error {
	tags, err := s.tagRepo.Find().ByName(tagName).All()
	if err != nil {
		log.Printf("[tag] RemoveTagValue: find tag: %v", err)
		return fmt.Errorf("查询标签失败: %w", err)
	}
	if len(tags) == 0 {
		return serr.NotFoundf("标签 '%s' 不存在", tagName)
	}

	val, err := s.tagRepo.FindValueByName(tags[0].TagID, value)
	if err != nil {
		log.Printf("[tag] RemoveTagValue: find value: %v", err)
		return fmt.Errorf("查询标签值失败: %w", err)
	}
	if val == nil {
		return serr.NotFoundf("标签值 '%s' 不存在", value)
	}
	return s.tagRepo.DeleteValue(val.ValueID)
}

func (s *Service) ListTagValues(tagName string) ([]model.TagValue, error) {
	tags, err := s.tagRepo.Find().ByName(tagName).All()
	if err != nil {
		return nil, fmt.Errorf("查询标签失败: %w", err)
	}
	if len(tags) == 0 {
		return nil, serr.NotFoundf("标签 '%s' 不存在", tagName)
	}
	return s.tagRepo.ListValues(tags[0].TagID)
}

func (s *Service) ListTagValuesBatch(tagNames []string) (map[string][]model.TagValue, error) {
	if len(tagNames) == 0 {
		return nil, nil
	}
	tags, err := s.tagRepo.FindByNames(tagNames)
	if err != nil {
		return nil, fmt.Errorf("查询标签失败: %w", err)
	}
	idToName := make(map[uint]string, len(tags))
	var ids []uint
	for _, t := range tags {
		idToName[t.TagID] = t.TagName
		ids = append(ids, t.TagID)
	}
	valsByID, err := s.tagRepo.ListValuesByTagIDs(ids)
	if err != nil {
		return nil, fmt.Errorf("查询标签值失败: %w", err)
	}
	result := make(map[string][]model.TagValue, len(tagNames))
	for _, name := range tagNames {
		result[name] = nil
	}
	for tagID, vals := range valsByID {
		if name, ok := idToName[tagID]; ok {
			result[name] = vals
		}
	}
	return result, nil
}

// CountTags returns the number of tag rows.
func (s *Service) CountTags() (int64, error) {
	n, err := s.tagRepo.Count()
	if err != nil {
		log.Printf("[tag] CountTags: %v", err)
		return 0, fmt.Errorf("统计标签失败: %w", err)
	}
	return n, nil
}
