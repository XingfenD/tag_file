package category

import (
	"fmt"
	"github.com/XingfenD/tag_file/internal/service/serr"
	"log"

	"github.com/XingfenD/tag_file/internal/model"
	repoCategory "github.com/XingfenD/tag_file/internal/repository/category"
	"gorm.io/gorm"
)

type Service struct {
	categoryRepo *repoCategory.Repository
}

func NewService(categoryRepo *repoCategory.Repository) *Service {
	return &Service{categoryRepo: categoryRepo}
}

// WithTx returns the same service bound to tx, for callers that already own a
// transaction (the tag service's review path).
func (s *Service) WithTx(tx *gorm.DB) *Service {
	return &Service{categoryRepo: s.categoryRepo.WithTx(tx)}
}

// FindByName returns a category by its unique name, or nil when absent.
func (s *Service) FindByName(name string) (*model.TagCategory, error) {
	return s.categoryRepo.Find().ByName(name).Exec()
}

func (s *Service) AddCategory(name string, description string) (*model.TagCategory, error) {
	existing, err := s.categoryRepo.Find().ByName(name).Exec()
	if err != nil {
		log.Printf("[category] AddCategory: check dup: %v", err)
		return nil, fmt.Errorf("查询分类项失败: %w", err)
	}
	if existing != nil {
		return nil, serr.Conflictf("分类项 '%s' 已存在", name)
	}

	category, err := s.categoryRepo.Create().SetName(name).SetDescription(description).Exec()
	if err != nil {
		log.Printf("[category] AddCategory: create: %v", err)
		return nil, serr.OnCreateRace(func() (bool, error) {
			existing, findErr := s.categoryRepo.Find().ByName(name).Exec()
			return existing != nil, findErr
		}, serr.Conflictf("分类项 '%s' 已存在", name), err,
			func(e error) error { return fmt.Errorf("创建分类项失败: %w", e) })
	}
	return category, nil
}

func (s *Service) RemoveCategory(name string) error {
	category, err := s.categoryRepo.Find().ByName(name).Exec()
	if err != nil {
		log.Printf("[category] RemoveCategory: find: %v", err)
		return fmt.Errorf("查询分类项失败: %w", err)
	}
	if category == nil {
		return serr.NotFoundf("分类项 '%s' 不存在", name)
	}

	hasTags, err := s.categoryRepo.HasTags(category.CategoryID)
	if err != nil {
		log.Printf("[category] RemoveCategory: check tags: %v", err)
		return fmt.Errorf("查询标签关联失败: %w", err)
	}
	if hasTags {
		return serr.Conflictf("分类项 '%s' 下存在标签，请先删除标签", name)
	}

	if err := s.categoryRepo.Delete().ByID(category.CategoryID).Exec(); err != nil {
		log.Printf("[category] RemoveCategory: delete: %v", err)
		return fmt.Errorf("删除分类项失败: %w", err)
	}
	return nil
}

func (s *Service) ListCategories(offset, limit int) ([]model.TagCategory, int64, error) {
	list, total, err := s.categoryRepo.List().Offset(offset).Limit(limit).Exec()
	if err != nil {
		log.Printf("[category] ListCategories: %v", err)
		return nil, 0, fmt.Errorf("查询分类项列表失败: %w", err)
	}
	return list, total, nil
}

func (s *Service) UpdateCategory(categoryID uint, newName string, newDescription *string) (*model.TagCategory, error) {
	category, err := s.categoryRepo.Find().ByID(categoryID).Exec()
	if err != nil {
		log.Printf("[category] UpdateCategory: find: %v", err)
		return nil, fmt.Errorf("查询分类项失败: %w", err)
	}
	if category == nil {
		return nil, serr.NotFoundf("分类项 ID %d 不存在", categoryID)
	}

	nameChanged := false
	if newName != "" && newName != category.CategoryName {
		existing, err := s.categoryRepo.Find().ByName(newName).Exec()
		if err != nil {
			log.Printf("[category] UpdateCategory: check name dup: %v", err)
			return nil, fmt.Errorf("查询分类项失败: %w", err)
		}
		if existing != nil && existing.CategoryID != categoryID {
			return nil, serr.Conflictf("分类项 '%s' 已存在", newName)
		}
		category.CategoryName = newName
		nameChanged = true
	}
	descChanged := false
	if newDescription != nil && *newDescription != category.Description {
		category.Description = *newDescription
		descChanged = true
	}

	// 只写实际变更的列，避免全列回写覆盖加载后他人的修改。
	if !nameChanged && !descChanged {
		return category, nil
	}
	upd := s.categoryRepo.Update(category)
	if nameChanged {
		upd.SetName(category.CategoryName)
	}
	if descChanged {
		upd.SetDescription(category.Description)
	}
	if err := upd.Exec(); err != nil {
		log.Printf("[category] UpdateCategory: save: %v", err)
		return nil, fmt.Errorf("更新分类项失败: %w", err)
	}
	return category, nil
}

// FindByID answers serr.NotFound when the category does not exist, so callers
// never branch on a nil sentinel.
func (s *Service) FindByID(id uint) (*model.TagCategory, error) {
	cat, err := s.categoryRepo.Find().ByID(id).Exec()
	if err != nil {
		return nil, err
	}
	if cat == nil {
		return nil, serr.NotFoundf("分类不存在")
	}
	return cat, nil
}

func (s *Service) SearchCategories(keyword string, offset, limit int) ([]model.TagCategory, int64, error) {
	if keyword == "" {
		return nil, 0, serr.Invalidf("搜索关键词不能为空")
	}
	return s.categoryRepo.Search().ByName(keyword).Offset(offset).Limit(limit).Exec()
}

func (s *Service) CountCategories() (int64, error) {
	n, err := s.categoryRepo.Count()
	if err != nil {
		log.Printf("[category] CountCategories: %v", err)
		return 0, fmt.Errorf("统计分类项失败: %w", err)
	}
	return n, nil
}
