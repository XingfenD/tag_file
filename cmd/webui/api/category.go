package api

import (
	"github.com/gin-gonic/gin"
)

type CategoryItem struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
	Desc string `json:"desc"`
}

// HandleListCategories returns the full, unpaged category list;
// the tag-page sidebar is its only consumer.
func (rt *Router) HandleListCategories(c *gin.Context) {
	categories, _, err := rt.CategorySvc.ListCategories(0, 0)
	if err != nil {
		respondServiceErr(c, err)
		return
	}

	items := make([]CategoryItem, len(categories))
	for i, cat := range categories {
		items[i] = CategoryItem{
			ID:   cat.CategoryID,
			Name: cat.CategoryName,
			Desc: cat.Description,
		}
	}
	respondOK(c, "ok", map[string]any{"items": items})
}

func (rt *Router) HandleAddCategory(c *gin.Context) {
	name := c.PostForm("name")
	desc := c.PostForm("description")
	cat, err := rt.CategorySvc.AddCategory(name, desc)
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "分类 «"+cat.CategoryName+"» 已添加", map[string]any{
		"id": cat.CategoryID,
	})
}

func (rt *Router) HandleUpdateCategory(c *gin.Context) {
	id, ok := parseUintParam(c, "id", "无效的ID")
	if !ok {
		return
	}
	name := c.PostForm("name")
	desc := optionalFormPtr(c, "description")
	cat, err := rt.CategorySvc.UpdateCategory(id, name, desc)
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "分类 «"+cat.CategoryName+"» 已更新")
}

// HandleRemoveCategory looks up the name by id and deletes by name (removal API is name-keyed).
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
	if err := rt.CategorySvc.RemoveCategory(cat.CategoryName); err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "分类 «"+cat.CategoryName+"» 已删除")
}
