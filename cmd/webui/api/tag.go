package api

import (
	"github.com/XingfenD/tag_file/internal/constant"
	"github.com/XingfenD/tag_file/internal/model"
	tagSvc "github.com/XingfenD/tag_file/internal/service/tag"
	"github.com/gin-gonic/gin"
)

type TagItem struct {
	ID       uint   `json:"id"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	CID      uint   `json:"cid"`
	ParentID uint   `json:"parent_id"`
	Category string `json:"category,omitempty"`
	Desc     string `json:"desc"`
}

// 0 is both a root tag's parent_id and the "no parent" value the write APIs take.
func parentIDOf(t model.Tag) uint {
	if t.ParentID == nil {
		return 0
	}
	return *t.ParentID
}

// TagTreeItem is a recursive JSON representation for tag tree views.
type TagTreeItem struct {
	Tag      TagItem        `json:"tag"`
	Children []*TagTreeItem `json:"children,omitempty"`
}

// HandleListTags supports ?category_id=&q=&view=tree|flat&page=N；q 强制平铺搜索，平铺分页返回完整标签路径。
func (rt *Router) HandleListTags(c *gin.Context) {
	q := c.Query("q")
	view := c.Query("view")
	if view == "" {
		view = "tree"
	}
	if q != "" {
		view = "flat"
	}

	categoryID := uint(0)
	categoryName := ""
	cid, ok := optionalUintQuery(c, "category_id", "无效的分类ID")
	if !ok {
		return
	}
	if cid != 0 {
		cat, err := rt.CategorySvc.FindByID(cid)
		if err != nil {
			respondServiceErr(c, err)
			return
		}
		categoryID = cat.CategoryID
		categoryName = cat.CategoryName
	}

	// all=1 is the autocomplete contract: one request, no paging loop and no
	// sidebar counts the caller never renders.
	unpaged := view == "flat" && c.Query("all") == "1"
	var counts map[uint]int64
	if !unpaged {
		var err error
		counts, err = rt.TagSvc.CountTagsByCategory()
		if err != nil {
			respondServiceErr(c, err)
			return
		}
	}

	if view == "tree" {
		tree, err := rt.TagSvc.ListTagTree(categoryID)
		if err != nil {
			respondServiceErr(c, err)
			return
		}
		catNames := map[uint]string{}
		if categoryID > 0 {
			catNames[categoryID] = categoryName
		} else {
			cats, _, err := rt.CategorySvc.ListCategories(0, 0)
			if err != nil {
				respondServiceErr(c, err)
				return
			}
			for _, cat := range cats {
				catNames[cat.CategoryID] = cat.CategoryName
			}
		}
		respondOK(c, "ok", map[string]any{
			"view":            "tree",
			"tree":            convertTagTree(tree, catNames),
			"depth_limit":     constant.TagDepthLimit,
			"category_counts": counts,
		})
		return
	}

	page := parsePage(c)

	catNames := map[uint]string{}
	if categoryID > 0 {
		catNames[categoryID] = categoryName
	}
	if q != "" && categoryID == 0 {
		cats, _, err := rt.CategorySvc.ListCategories(0, 0)
		if err != nil {
			respondServiceErr(c, err)
			return
		}
		for _, cat := range cats {
			catNames[cat.CategoryID] = cat.CategoryName
		}
	}

	load := func(offset, limit int) ([]tagSvc.TagWithPath, int64, error) {
		switch {
		case q != "":
			return rt.TagSvc.SearchTagsByCategoryID(categoryID, q, offset, limit)
		case unpaged:
			return rt.TagSvc.ListTagsByCategoryID(categoryID, 0, 0)
		default:
			return rt.TagSvc.ListTagsByCategoryID(categoryID, offset, limit)
		}
	}
	var tags []tagSvc.TagWithPath
	var pg Pagination
	var err error
	if unpaged {
		var total int64
		tags, total, err = load(0, 0)
		pg = computePagination(total, 1, int(total))
	} else {
		tags, pg, err = loadPaged(page, defaultPageSize, load)
	}
	if err != nil {
		respondServiceErr(c, err)
		return
	}

	tagItems := make([]TagItem, len(tags))
	for i, t := range tags {
		catName := t.Category.CategoryName
		if catName == "" {
			catName = catNames[t.CategoryID]
		}
		tagItems[i] = TagItem{
			ID:       t.TagID,
			Name:     t.TagName,
			Path:     t.Path,
			CID:      t.CategoryID,
			ParentID: parentIDOf(t.Tag),
			Category: catName,
			Desc:     t.Description,
		}
	}
	resp := map[string]any{
		"view":       "flat",
		"items":      tagItems,
		"pagination": pg,
	}
	if counts != nil {
		resp["category_counts"] = counts
	}
	respondOK(c, "ok", resp)
}

func convertTagTree(nodes []tagSvc.TagTreeNode, catNames map[uint]string) []*TagTreeItem {
	items := make([]*TagTreeItem, 0, len(nodes))
	for _, n := range nodes {
		item := &TagTreeItem{
			Tag: TagItem{
				ID:       n.Tag.TagID,
				Name:     n.Tag.TagName,
				Path:     n.Path,
				CID:      n.Tag.CategoryID,
				ParentID: parentIDOf(n.Tag),
				Category: catNames[n.Tag.CategoryID],
				Desc:     n.Tag.Description,
			},
		}
		if len(n.Children) > 0 {
			item.Children = convertTagTree(n.Children, catNames)
		}
		items = append(items, item)
	}
	return items
}

func (rt *Router) HandleAddTag(c *gin.Context) {
	tagName := c.PostForm("tag_name")
	desc := c.PostForm("description")

	categoryID, ok := parseUintForm(c, "category_id", "无效的分类ID")
	if !ok {
		return
	}
	parentPtr, ok := optionalUintFormPtr(c, "parent_tag_id", "无效的父标签ID")
	if !ok {
		return
	}
	parentID := uint(0)
	if parentPtr != nil {
		parentID = *parentPtr
	}

	cat, err := rt.CategorySvc.FindByID(categoryID)
	if err != nil {
		respondServiceErr(c, err)
		return
	}

	if _, err := rt.TagSvc.AddTag(cat.CategoryID, tagName, desc, parentID); err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "标签 «"+tagName+"» 已添加")
}

// HandleUpdateTag takes parent_tag_id with three meanings: absent keeps the
// current parent, 0 moves the tag to root, and any other id names the new parent.
func (rt *Router) HandleUpdateTag(c *gin.Context) {
	id, ok := parseUintParam(c, "id", "无效的ID")
	if !ok {
		return
	}
	name := c.PostForm("tag_name")
	desc := optionalFormPtr(c, "description")
	parentID, ok := optionalUintFormPtr(c, "parent_tag_id", "无效的父标签ID")
	if !ok {
		return
	}
	tag, err := rt.TagSvc.UpdateTag(id, name, desc, parentID)
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "标签 «"+tag.TagName+"» 已更新")
}

func (rt *Router) HandleRemoveTag(c *gin.Context) {
	id, ok := parseUintParam(c, "id", "无效的ID")
	if !ok {
		return
	}

	tag, err := rt.TagSvc.FindByID(id)
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	if err := rt.TagSvc.RemoveTagByID(id); err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "标签 «"+tag.TagName+"» 已删除")
}

// tagValueItem is the JSON representation of one preset value in the tag
// value dictionary.
type tagValueItem struct {
	ID    uint   `json:"id"`
	Value string `json:"value"`
}

func (rt *Router) HandleListTagValues(c *gin.Context) {
	tagID, ok := parseUintQuery(c, "tag_id", "无效的标签ID")
	if !ok {
		return
	}
	values, err := rt.TagSvc.ListTagValuesByID(tagID)
	if err != nil {
		respondServiceErr(c, err)
		return
	}

	items := make([]tagValueItem, 0, len(values))
	for _, v := range values {
		items = append(items, tagValueItem{ID: v.ValueID, Value: v.Value})
	}

	respondOK(c, "ok", map[string]any{"values": items})
}

// HandleListTagValuesBatch 以 tag id 为键返回：嵌套标签名跨父级重复，按名字无法定位预置值属于哪条。
func (rt *Router) HandleListTagValuesBatch(c *gin.Context) {
	ids, ok := parseIDQuery(c, "ids", "缺少 ids 参数", "ids 必须是逗号分隔的正整数标签 ID")
	if !ok {
		return
	}

	result, err := rt.TagSvc.ListTagValuesBatch(ids)
	if err != nil {
		respondServiceErr(c, err)
		return
	}

	valuesMap := make(map[uint][]tagValueItem, len(result))
	for tagID, vals := range result {
		items := make([]tagValueItem, 0, len(vals))
		for _, v := range vals {
			items = append(items, tagValueItem{ID: v.ValueID, Value: v.Value})
		}
		valuesMap[tagID] = items
	}

	respondOK(c, "ok", map[string]any{"values": valuesMap})
}

func (rt *Router) HandleAddTagValue(c *gin.Context) {
	tagID, ok := parseUintForm(c, "tag_id", "无效的标签ID")
	if !ok {
		return
	}
	val := c.PostForm("value")
	if val == "" {
		respondErr(c, "值不能为空")
		return
	}
	if _, err := rt.TagSvc.AddTagValueByID(tagID, val); err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "值 «"+val+"» 已添加")
}

func (rt *Router) HandleRemoveTagValue(c *gin.Context) {
	tagID, ok := parseUintQuery(c, "tag_id", "无效的标签ID")
	if !ok {
		return
	}
	val := c.Query("value")
	if val == "" {
		respondErr(c, "值不能为空")
		return
	}
	if err := rt.TagSvc.RemoveTagValueByID(tagID, val); err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "值 «"+val+"» 已删除")
}
