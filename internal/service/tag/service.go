package tag

import (
	"errors"
	"fmt"
	"log"

	"github.com/XingfenD/tag_file/internal/model"
	repoTag "github.com/XingfenD/tag_file/internal/repository/tag"
	"github.com/XingfenD/tag_file/internal/service/serr"
	"github.com/XingfenD/tag_file/internal/service/validate"
	"gorm.io/gorm"
)

type Service struct {
	tagRepo *repoTag.Repository
}

func NewService(tagRepo *repoTag.Repository) *Service {
	return &Service{tagRepo: tagRepo}
}

func (s *Service) WithTx(tx *gorm.DB) *Service {
	clone := *s
	clone.tagRepo = s.tagRepo.WithTx(tx)
	return &clone
}

// Root tag names are globally unique; nested names are scoped to their parent.
func (s *Service) AddTag(categoryID uint, tagName string, description string, parentID uint) (*model.Tag, error) {
	tagName, err := validate.Name(tagName, "标签名", true)
	if err != nil {
		return nil, err
	}
	var parent *uint
	if parentID != 0 {
		found, err := s.tagRepo.ByID(parentID).Preload("Category").Exec()
		if err != nil {
			log.Printf("[tag] AddTag: find parent: %v", err)
			return nil, fmt.Errorf("查询父标签失败: %w", err)
		}
		if found == nil {
			return nil, serr.NotFoundf("父标签 ID %d 不存在", parentID)
		}
		if found.CategoryID != categoryID {
			return nil, serr.Invalidf("父标签 ID %d 不属于目标分类", parentID)
		}
		parent = &found.TagID
	}

	existing, err := s.tagRepo.Find().ByParentAndName(parent, tagName).All()
	if err != nil {
		log.Printf("[tag] AddTag: check dup: %v", err)
		return nil, fmt.Errorf("查询标签失败: %w", err)
	}
	if len(existing) > 0 {
		return nil, serr.Conflictf("标签 '%s' 在此层级已存在", tagName)
	}

	tag, err := s.tagRepo.Create().SetName(tagName).SetCategoryID(categoryID).SetParentID(parent).SetDescription(description).Exec()
	if err != nil {
		log.Printf("[tag] AddTag: create: %v", err)
		return nil, fmt.Errorf("创建标签失败: %w", err)
	}
	return tag, nil
}

// A specific category is already loaded by the caller; categoryID 0 preloads it.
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

func (s *Service) UpdateTag(tagID uint, newName string, newDescription *string, newParentID *uint) (*model.Tag, error) {
	tag, err := s.tagRepo.ByID(tagID).Preload("Category").Exec()
	if err != nil {
		log.Printf("[tag] UpdateTag: find: %v", err)
		return nil, fmt.Errorf("查询标签失败: %w", err)
	}
	if tag == nil {
		return nil, serr.NotFoundf("标签 ID %d 不存在", tagID)
	}

	nameChanged := false
	if newName != "" {
		normalized, err := validate.Name(newName, "标签名", true)
		if err != nil {
			return nil, err
		}
		if normalized != tag.TagName {
			tag.TagName = normalized
			nameChanged = true
		}
	}

	parentChanged, newParent, err := s.resolveParentChange(tag, newParentID)
	if err != nil {
		return nil, err
	}
	if parentChanged {
		tag.ParentID = newParent
	}

	descChanged := false
	if newDescription != nil && *newDescription != tag.Description {
		tag.Description = *newDescription
		descChanged = true
	}

	if nameChanged || parentChanged {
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

// resolveParentChange handles nil (keep), 0 (root), and same-category non-cycle ids.
func (s *Service) resolveParentChange(tag *model.Tag, newParentID *uint) (bool, *uint, error) {
	if newParentID == nil {
		return false, nil, nil
	}
	if *newParentID == 0 {
		return true, nil, nil
	}
	if *newParentID == tag.TagID {
		return false, nil, serr.Invalidf("不能将自己设为父标签")
	}
	if tag.ParentID != nil && *tag.ParentID == *newParentID {
		return false, nil, nil
	}
	parent, err := s.tagRepo.ByID(*newParentID).Preload("Category").Exec()
	if err != nil {
		log.Printf("[tag] UpdateTag: find parent: %v", err)
		return false, nil, fmt.Errorf("查询父标签失败: %w", err)
	}
	if parent == nil {
		return false, nil, serr.NotFoundf("父标签 ID %d 不存在", *newParentID)
	}
	if parent.CategoryID != tag.CategoryID {
		return false, nil, serr.Invalidf("不能跨分类移动标签（父标签属于 '%s'，当前标签属于 '%s'）", parent.Category.CategoryName, tag.Category.CategoryName)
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

// Tree nodes carry their Category because tree views read it.
func (s *Service) ListTagTree(categoryID uint) ([]TagTreeNode, error) {
	allTags, _, err := s.listTags(categoryID, 0, 0, true)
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

// Unknown names return nil so search can map them to a constant false clause.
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
	count, err := s.tagRepo.Delete().ByID(id).ExecCount()
	if err != nil {
		var conflict *repoTag.RootTagConflictError
		if errors.As(err, &conflict) {
			return serr.Conflictf("删除后根标签 '%s' 会重名", conflict.TagName)
		}
		log.Printf("[tag] RemoveTagByID: %v", err)
		return fmt.Errorf("删除标签失败: %w", err)
	}
	if count == 0 {
		return serr.NotFoundf("标签 ID %d 不存在", id)
	}
	return nil
}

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

func (s *Service) SearchTagsByCategoryID(categoryID uint, keyword string, offset, limit int) ([]model.Tag, int64, error) {
	if keyword == "" {
		return nil, 0, serr.Invalidf("搜索关键词不能为空")
	}
	return s.tagRepo.Search().ByName(keyword).ByCategory(categoryID).Offset(offset).Limit(limit).Exec()
}

func (s *Service) AddTagValueByID(tagID uint, value string) (*model.TagValue, error) {
	if _, err := s.FindByID(tagID); err != nil {
		return nil, err
	}
	value, err := validate.Value(value, "标签值", true)
	if err != nil {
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

func (s *Service) ListTagValuesByID(tagID uint) ([]model.TagValue, error) {
	if _, err := s.FindByID(tagID); err != nil {
		return nil, err
	}
	return s.tagRepo.ListValues(tagID)
}

// Keyed by tag id because nested tag names repeat across parents.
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
