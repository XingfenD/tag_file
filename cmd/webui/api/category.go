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
// Supports ?q=<search>&page=N and ?all=1 (unpaged full list).
func (rt *Router) HandleListCategories(c *gin.Context) {
	q := c.Query("q")
	if c.Query("all") == "1" && q == "" {
		items, pg, err := rt.listCategories("", 1, 0)
		if err != nil {
			respondServiceErr(c, err)
			return
		}
		respondOK(c, "ok", map[string]any{
			"items":      items,
			"pagination": pg,
		})
		return
	}

	page := parsePage(c)
	items, updatedPg, err := rt.listCategories(q, page, 10)
	if err != nil {
		respondServiceErr(c, err)
		return
	}

	respondOK(c, "ok", map[string]any{
		"items":      items,
		"pagination": updatedPg,
	})
}

// listCategories returns categorized items with pagination. pageSize 0 returns all rows.
func (rt *Router) listCategories(q string, page, pageSize int) ([]CategoryItem, Pagination, error) {
	var categories []model.TagCategory
	var total int64
	var err error

	offset := 0
	if pageSize > 0 {
		offset = (page - 1) * pageSize
	}
	if q != "" {
		categories, total, err = rt.CategorySvc.SearchCategories(q, offset, pageSize)
	} else {
		categories, total, err = rt.CategorySvc.ListCategories(offset, pageSize)
	}
	if err != nil {
		return nil, Pagination{}, err
	}

	var updatedPg Pagination
	if pageSize == 0 {
		updatedPg = computePagination(total, 1, int(total))
	} else {
		updatedPg = computePagination(total, page, pageSize)
		if updatedPg.Page != page {
			// Answer the last page with its rows instead of an empty page the
			// client would immediately request again.
			page = updatedPg.Page
			offset = (page - 1) * pageSize
			if q != "" {
				categories, total, err = rt.CategorySvc.SearchCategories(q, offset, pageSize)
			} else {
				categories, total, err = rt.CategorySvc.ListCategories(offset, pageSize)
			}
			if err != nil {
				return nil, Pagination{}, err
			}
			updatedPg = computePagination(total, page, pageSize)
		}
	}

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
	var desc *string
	if v, ok := c.GetPostForm("description"); ok {
		desc = &v
	}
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
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	if cat == nil {
		respondNotFound(c, "分类不存在")
		return
	}
	if err := rt.CategorySvc.RemoveCategory(cat.CategoryName); err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "分类 «"+cat.CategoryName+"» 已删除")
}
