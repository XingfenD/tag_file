package api

import (
	"github.com/XingfenD/tag_file/internal/model"
	"github.com/gin-gonic/gin"
)

// CategoryItem is the JSON representation of a tag category.
type CategoryItem struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
	Desc string `json:"desc"`
}

// HandleListCategories responds to GET /api/categories.
// Supports ?q=<search>&page=N for search and pagination.
func (rt *Router) HandleListCategories(c *gin.Context) {
	q := c.Query("q")
	pg := parsePagination(c, 0, 10)

	items, updatedPg, err := rt.listCategories(q, pg)
	if err != nil {
		respondServiceErr(c, err)
		return
	}

	respondOK(c, "ok", map[string]any{
		"items":      items,
		"pagination": updatedPg,
	})
}

// listCategories returns categorized items with pagination.
func (rt *Router) listCategories(q string, pg Pagination) ([]CategoryItem, Pagination, error) {
	var categories []model.TagCategory
	var total int64
	var err error

	offset := (pg.Page - 1) * pg.PageSize
	if q != "" {
		categories, total, err = rt.CategorySvc.SearchCategories(q, offset, pg.PageSize)
	} else {
		categories, total, err = rt.CategorySvc.ListCategories(offset, pg.PageSize)
	}
	if err != nil {
		return nil, pg, err
	}

	updatedPg := computePagination(total, pg.Page, pg.PageSize)

	items := make([]CategoryItem, len(categories))
	for i, c := range categories {
		items[i] = CategoryItem{
			ID:   c.CategoryID,
			Name: c.CategoryName,
			Desc: c.Description,
		}
	}
	return items, updatedPg, nil
}

// HandleAddCategory responds to POST /api/categories.
// Reads name and description from form data.
func (rt *Router) HandleAddCategory(c *gin.Context) {
	name := c.PostForm("name")
	desc := c.PostForm("description")
	cat, err := rt.CategorySvc.AddCategory(name, desc)
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "分类 «"+name+"» 已添加", map[string]any{
		"category": map[string]any{
			"id":   cat.CategoryID,
			"name": cat.CategoryName,
			"desc": cat.Description,
		},
	})
}

// HandleUpdateCategory responds to PUT /api/categories/:id.
// Reads name and description from form data.
func (rt *Router) HandleUpdateCategory(c *gin.Context) {
	id, ok := parseUintParam(c, "id", "无效的ID")
	if !ok {
		return
	}
	name := c.PostForm("name")
	desc := c.PostForm("description")
	if _, err := rt.CategorySvc.UpdateCategory(id, name, desc); err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "分类 «"+name+"» 已更新")
}

// HandleRemoveCategory responds to DELETE /api/categories/:id.
// Looks up the category name by ID, then removes it by name.
func (rt *Router) HandleRemoveCategory(c *gin.Context) {
	id, ok := parseUintParam(c, "id", "无效的ID")
	if !ok {
		return
	}

	cat, err := rt.CategorySvc.FindByID(id)
	if err != nil || cat == nil {
		respondNotFound(c, "分类不存在")
		return
	}
	if err := rt.CategorySvc.RemoveCategory(cat.CategoryName); err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "分类 «"+cat.CategoryName+"» 已删除")
}
