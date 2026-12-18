package tag

import (
	"errors"
	"fmt"
	"log"

	"github.com/XingfenD/tag_file/internal/model"
	repoTag "github.com/XingfenD/tag_file/internal/repository/tag"
	categorySvc "github.com/XingfenD/tag_file/internal/service/category"
	"github.com/XingfenD/tag_file/internal/service/serr"
	"gorm.io/gorm"
)

type Service struct {
	tagRepo     *repoTag.Repository
	categorySvc *categorySvc.Service
}

func NewService(tagRepo *repoTag.Repository, categorySvc *categorySvc.Service) *Service {
	return &Service{
		tagRepo:     tagRepo,
		categorySvc: categorySvc,
	}
}

// WithTx returns the same service bound to tx, so a caller that already owns a
// transaction runs this service's invariants inside it.
func (s *Service) WithTx(tx *gorm.DB) *Service {
	clone := *s
	clone.tagRepo = s.tagRepo.WithTx(tx)
	clone.categorySvc = s.categorySvc.WithTx(tx)
	return &clone
}

// AddTag addresses a category by name; callers that already hold the id use
// AddTagByCategoryID and skip the lookup.
func (s *Service) AddTag(categoryName string, tagName string, description string, parentTagName string) (*model.Tag, error) {
	category, err := s.categorySvc.FindByName(categoryName)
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
		parents, err := s.tagRepo.Find().ByNameAndCategory(parentTagName, categoryID).Preload("Category").All()
		if err != nil {
			log.Printf("[tag] AddTag: find parent: %v", err)
			return nil, fmt.Errorf("查询父标签失败: %w", err)
		}
		if len(parents) == 0 {
			return nil, serr.NotFoundf("父标签 '%s' 不存在", parentTagName)
		}
		/* 嵌套标签名跨父级可重复：同名父级不止一个时不能任取其一，
		   与 UpdateTag 的按名解析保持同样的歧义报错。 */
		if len(parents) > 1 {
			return nil, s.ambiguousTagError(parentTagName, parents)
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
	tagID, err := s.ResolveTagID(tagName)
	if err != nil {
		return 0, err
	}
	count, err := s.tagRepo.Delete().ByID(tagID).ExecCount()
	if err != nil {
		log.Printf("[tag] RemoveTag: %v", err)
		return 0, fmt.Errorf("删除标签失败: %w", err)
	}
	if count == 0 {
		return 0, serr.NotFoundf("标签 '%s' 不存在", tagName)
	}
	return count, nil
}

// ListTags lists tags, optionally narrowed to one category name, with Category
// populated on every returned row.
func (s *Service) ListTags(categoryName string, offset, limit int) ([]model.Tag, int64, error) {
	if categoryName == "" {
		return s.listTags(0, offset, limit, true)
	}
	category, err := s.categorySvc.FindByName(categoryName)
	if err != nil {
		log.Printf("[tag] ListTags: find category: %v", err)
		return nil, 0, fmt.Errorf("查询分类项失败: %w", err)
	}
	if category == nil {
		return nil, 0, serr.NotFoundf("分类项 '%s' 不存在", categoryName)
	}
	list, total, err := s.listTags(category.CategoryID, offset, limit, false)
	if err != nil {
		return nil, 0, err
	}
	for i := range list {
		list[i].Category = *category
	}
	return list, total, nil
}

// ListTagsByCategoryID lists one category's tags; 0 means every category.
// When categoryID > 0 the caller already holds the category, so the Category
// relation is not preloaded; categoryID == 0 preloads it for cross-category lists.
func (s *Service) ListTagsByCategoryID(categoryID uint, offset, limit int) ([]model.Tag, int64, error) {
	return s.listTags(categoryID, offset, limit, categoryID == 0)
}

func (s *Service) listTags(categoryID uint, offset, limit int, preloadCategory bool) ([]model.Tag, int64, error) {
	op := s.tagRepo.List().Offset(offset).Limit(limit)
	if !preloadCategory {
		op = op.Plain()
	}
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

func (s *Service) UpdateTag(tagID uint, newName string, newDescription *string, newParentTagName *string) (*model.Tag, error) {
	tag, err := s.tagRepo.ByID(tagID).Preload("Category").Exec()
	if err != nil {
		log.Printf("[tag] UpdateTag: find: %v", err)
		return nil, fmt.Errorf("查询标签失败: %w", err)
	}
	if tag == nil {
		return nil, serr.NotFoundf("标签 ID %d 不存在", tagID)
	}

	nameChanged := false
	if newName != "" && newName != tag.TagName {
		tag.TagName = newName
		nameChanged = true
	}

	parentChanged, newParentID, err := s.resolveParentChange(tag, newParentTagName)
	if err != nil {
		return nil, err
	}
	if parentChanged {
		tag.ParentID = newParentID
	}

	descChanged := false
	if newDescription != nil && *newDescription != tag.Description {
		tag.Description = *newDescription
		descChanged = true
	}

	if newName != "" || parentChanged {
		existing, err := s.tagRepo.Find().ByParentAndName(tag.ParentID, tag.TagName).All()
		if err != nil {
			log.Printf("[tag] UpdateTag: check dup: %v", err)
			return nil, fmt.Errorf("查询标签失败: %w", err)
		}
		for _, t := range existing {
			if t.TagID != tagID {
				return nil, serr.Conflictf("标签 '%s' 在此层级已存在", tag.TagName)
			}
		}
	}

	// 只写实际变更的列：全列回写会把加载与写入之间他人改掉的列静默覆盖。
	if !nameChanged && !descChanged && !parentChanged {
		return tag, nil
	}
	upd := s.tagRepo.Update(tag)
	if nameChanged {
		upd.SetName(tag.TagName)
	}
	if descChanged {
		upd.SetDescription(tag.Description)
	}
	if parentChanged {
		upd.SetParentID(tag.ParentID)
	}
	if err := upd.Exec(); err != nil {
		log.Printf("[tag] UpdateTag: save: %v", err)
		return nil, fmt.Errorf("更新标签失败: %w", err)
	}
	return tag, nil
}

// resolveParentChange interprets the newParentTagName contract: nil means no
// parent change requested, empty string moves the tag to root, otherwise the
// name must resolve to a same-category ancestor-free tag.
func (s *Service) resolveParentChange(tag *model.Tag, newParentTagName *string) (bool, *uint, error) {
	if newParentTagName == nil {
		return false, nil, nil
	}
	if tag.ParentID != nil {
		oldParent, _ := s.tagRepo.ByID(*tag.ParentID).Exec()
		if oldParent != nil && oldParent.TagName == *newParentTagName {
			return false, nil, nil
		}
	}
	if *newParentTagName == "" {
		return true, nil, nil
	}
	parent, err := s.tagByNameStrict(*newParentTagName)
	if err != nil {
		if errors.Is(err, serr.NotFound) {
			return false, nil, serr.NotFoundf("父标签 '%s' 不存在", *newParentTagName)
		}
		return false, nil, err
	}
	if parent.CategoryID != tag.CategoryID {
		return false, nil, serr.Invalidf("不能跨分类移动标签（'%s' 属于 '%s'，当前标签属于 '%s'）", *newParentTagName, parent.Category.CategoryName, tag.Category.CategoryName)
	}
	if parent.TagID == tag.TagID {
		return false, nil, serr.Invalidf("不能将自己设为父标签")
	}
	descIDs, err := s.tagRepo.GetDescendantIDs(tag.TagID)
	if err != nil {
		log.Printf("[tag] UpdateTag: find descendants: %v", err)
		return false, nil, fmt.Errorf("查询子孙标签失败: %w", err)
	}
	for _, id := range descIDs {
		if id == parent.TagID {
			return false, nil, serr.Invalidf("不能将子孙标签设为父标签（循环引用）")
		}
	}
	return true, &parent.TagID, nil
}

func (s *Service) ListTagTree(categoryName string) ([]TagTreeNode, error) {
	allTags, _, err := s.ListTags(categoryName, 0, 0)
	if err != nil {
		return nil, err
	}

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

// ResolveNameWithDescendants returns the ids of every tag named name plus its
// descendants. An unknown name returns nil without error so search can map it
// to a constant clause.
func (s *Service) ResolveNameWithDescendants(name string) ([]uint, error) {
	tags, err := s.tagRepo.FindByNames([]string{name})
	if err != nil {
		log.Printf("[tag] ResolveNameWithDescendants: find: %v", err)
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

func (s *Service) RemoveTagByID(id uint) error {
	return s.tagRepo.Delete().ByID(id).Exec()
}

// FindByID answers serr.NotFound（带 id 的中文文案）当标签不存在。
func (s *Service) FindByID(id uint) (*model.Tag, error) {
	tag, err := s.tagRepo.ByID(id).Exec()
	if err != nil {
		return nil, err
	}
	if tag == nil {
		return nil, serr.NotFoundf("标签 %d 不存在", id)
	}
	return tag, nil
}

// SearchTagsByCategoryID searches tag names inside one category; 0 means every
// category, so a caller that validated a category filter never silently gets
// cross-category hits.
func (s *Service) SearchTagsByCategoryID(categoryID uint, keyword string, offset, limit int) ([]model.Tag, int64, error) {
	if keyword == "" {
		return nil, 0, serr.Invalidf("搜索关键词不能为空")
	}
	return s.tagRepo.Search().ByName(keyword).ByCategory(categoryID).Offset(offset).Limit(limit).Exec()
}

// tagByNameStrict resolves a tag by name without picking blindly: nested names
// repeat across parents, so a miss answers NotFound and multiple matches an
// ambiguity error; the returned tag carries its preloaded Category.
func (s *Service) tagByNameStrict(name string) (*model.Tag, error) {
	tags, err := s.tagRepo.Find().ByName(name).Preload("Category").All()
	if err != nil {
		log.Printf("[tag] find by name: %v", err)
		return nil, fmt.Errorf("查询标签失败: %w", err)
	}
	switch len(tags) {
	case 0:
		return nil, serr.NotFoundf("标签 '%s' 不存在", name)
	case 1:
		return &tags[0], nil
	default:
		return nil, s.ambiguousTagError(name, tags)
	}
}

func (s *Service) AddTagValue(tagName string, value string) (*model.TagValue, error) {
	tag, err := s.tagByNameStrict(tagName)
	if err != nil {
		return nil, err
	}
	return s.AddTagValueByID(tag.TagID, value)
}

// AddTagValueByID targets one tag without name resolution; the WebUI passes
// tag ids so nested same-name tags can never be guessed apart.
func (s *Service) AddTagValueByID(tagID uint, value string) (*model.TagValue, error) {
	if _, err := s.FindByID(tagID); err != nil {
		return nil, err
	}
	existing, err := s.tagRepo.FindValueByName(tagID, value)
	if err != nil {
		log.Printf("[tag] AddTagValue: check dup: %v", err)
		return nil, fmt.Errorf("查询标签值失败: %w", err)
	}
	if existing != nil {
		return nil, serr.Conflictf("标签值 '%s' 已存在", value)
	}

	val := &model.TagValue{TagID: tagID, Value: value}
	if err := s.tagRepo.CreateValue(val); err != nil {
		log.Printf("[tag] AddTagValue: create: %v", err)
		return nil, fmt.Errorf("创建标签值失败: %w", err)
	}
	return val, nil
}

func (s *Service) RemoveTagValue(tagName string, value string) error {
	tag, err := s.tagByNameStrict(tagName)
	if err != nil {
		return err
	}
	return s.RemoveTagValueByID(tag.TagID, value)
}

// RemoveTagValueByID targets one tag without name resolution.
func (s *Service) RemoveTagValueByID(tagID uint, value string) error {
	if _, err := s.FindByID(tagID); err != nil {
		return err
	}
	val, err := s.tagRepo.FindValueByName(tagID, value)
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
	tag, err := s.tagByNameStrict(tagName)
	if err != nil {
		return nil, err
	}
	return s.tagRepo.ListValues(tag.TagID)
}

// ListTagValuesByID targets one tag without name resolution.
func (s *Service) ListTagValuesByID(tagID uint) ([]model.TagValue, error) {
	return s.tagRepo.ListValues(tagID)
}

// ListTagValuesBatch returns preset values keyed by tag id. Presets belong to a
// TagID, and nested tag names repeat across parents, so no name key is possible.
func (s *Service) ListTagValuesBatch(tagIDs []uint) (map[uint][]model.TagValue, error) {
	if len(tagIDs) == 0 {
		return nil, nil
	}
	return s.tagRepo.ListValuesByTagIDs(tagIDs)
}

func (s *Service) CountTags() (int64, error) {
	n, err := s.tagRepo.Count()
	if err != nil {
		log.Printf("[tag] CountTags: %v", err)
		return 0, fmt.Errorf("统计标签失败: %w", err)
	}
	return n, nil
}
