package api

import (
	"sort"
	"strconv"
	"strings"

	"github.com/XingfenD/tag_file/internal/model"
	tagSvc "github.com/XingfenD/tag_file/internal/service/tag"
	"github.com/gin-gonic/gin"
)

// TagItem is the JSON representation of a tag.
type TagItem struct {
	ID       uint   `json:"id"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	CID      uint   `json:"cid"`
	Category string `json:"category,omitempty"`
	Desc     string `json:"desc"`
}

// TagTreeItem is a recursive JSON representation for tag tree views.
type TagTreeItem struct {
	Tag      TagItem        `json:"tag"`
	Children []*TagTreeItem `json:"children,omitempty"`
}

// HandleListTags responds to GET /api/tags.
// Supports ?category_id=X&q=X&view=tree|flat&page=N.
// If view=tree, returns tree JSON. If q is set, forces flat view with search.
// If flat, returns paginated list with full tag paths.
func (rt *Router) HandleListTags(c *gin.Context) {
	categoryIDStr := c.Query("category_id")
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
	if categoryIDStr != "" {
		cid, ok := optionalUintQuery(c, "category_id")
		if !ok {
			respondErr(c, "无效的分类ID")
			return
		}
		if cid != 0 {
			cat, err := rt.CategorySvc.FindByID(cid)
			if err != nil {
				respondServiceErr(c, err)
				return
			}
			if cat == nil {
				respondNotFound(c, "分类不存在")
				return
			}
			categoryID = cat.CategoryID
			categoryName = cat.CategoryName
		}
	}

	if view == "tree" {
		tree, err := rt.TagSvc.ListTagTree(categoryName)
		if err != nil {
			respondServiceErr(c, err)
			return
		}
		tagIDs := make([]uint, 0, 16)
		var collect func([]tagSvc.TagTreeNode)
		collect = func(nodes []tagSvc.TagTreeNode) {
			for _, n := range nodes {
				tagIDs = append(tagIDs, n.Tag.TagID)
				collect(n.Children)
			}
		}
		collect(tree)
		paths := rt.TagSvc.TagPathsByIDs(tagIDs)
		treeItems := convertTagTree(tree, paths)
		respondOK(c, "ok", map[string]any{
			"view": "tree",
			"tree": treeItems,
		})
		return
	}

	// all=1 is the autocomplete contract: one request, no paging loop.
	unpaged := c.Query("all") == "1"
	page := parsePage(c)
	const pageSize = 10
	var tags []model.Tag
	var total int64
	var err error

	load := func(page int) ([]model.Tag, int64, error) {
		switch {
		case q != "":
			return rt.TagSvc.SearchTags(q, (page-1)*pageSize, pageSize)
		case unpaged:
			return rt.TagSvc.ListTagsByCategoryID(categoryID, 0, 0)
		default:
			return rt.TagSvc.ListTagsByCategoryID(categoryID, (page-1)*pageSize, pageSize)
		}
	}
	tags, total, err = load(page)
	if err != nil {
		respondServiceErr(c, err)
		return
	}

	var pg Pagination
	if unpaged {
		pg = computePagination(total, 1, int(total))
	} else {
		pg = computePagination(total, page, pageSize)
		if pg.Page != page {
			// Answer the last page with its rows instead of an empty page the
			// client would immediately request again.
			tags, total, err = load(pg.Page)
			if err != nil {
				respondServiceErr(c, err)
				return
			}
			pg = computePagination(total, pg.Page, pageSize)
		}
	}

	tagIDs := make([]uint, len(tags))
	for i, t := range tags {
		tagIDs[i] = t.TagID
	}
	paths := rt.TagSvc.TagPathsByIDs(tagIDs)

	tagItems := make([]TagItem, len(tags))
	for i, t := range tags {
		catName := t.Category.CategoryName
		if catName == "" && categoryName != "" {
			catName = categoryName
		}
		tagItems[i] = TagItem{
			ID:       t.TagID,
			Name:     t.TagName,
			Path:     paths[t.TagID],
			CID:      t.CategoryID,
			Category: catName,
			Desc:     t.Description,
		}
	}
	sort.Slice(tagItems, func(i, j int) bool {
		return tagItems[i].Path < tagItems[j].Path
	})

	respondOK(c, "ok", map[string]any{
		"view":       "flat",
		"items":      tagItems,
		"pagination": pg,
	})
}

// convertTagTree recursively converts service-level TagTreeNode to API-level TagTreeItem.
func convertTagTree(nodes []tagSvc.TagTreeNode, paths map[uint]string) []*TagTreeItem {
	items := make([]*TagTreeItem, 0, len(nodes))
	for _, n := range nodes {
		path := paths[n.Tag.TagID]
		item := &TagTreeItem{
			Tag: TagItem{
				ID:       n.Tag.TagID,
				Name:     n.Tag.TagName,
				Path:     path,
				CID:      n.Tag.CategoryID,
				Category: n.Tag.Category.CategoryName,
				Desc:     n.Tag.Description,
			},
		}
		if len(n.Children) > 0 {
			item.Children = convertTagTree(n.Children, paths)
		}
		items = append(items, item)
	}
	return items
}

// HandleAddTag responds to POST /api/tags.
// Reads category_id, tag_name, description, parent_tag_name from form data.
func (rt *Router) HandleAddTag(c *gin.Context) {
	tagName := c.PostForm("tag_name")
	desc := c.PostForm("description")
	parentTagName := c.PostForm("parent_tag_name")

	categoryID, ok := parseUintForm(c, "category_id", "无效的分类ID")
	if !ok {
		return
	}

	cat, err := rt.CategorySvc.FindByID(categoryID)
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	if cat == nil {
		respondNotFound(c, "分类不存在")
		return
	}

	if _, err := rt.TagSvc.AddTagByCategoryID(cat.CategoryID, tagName, desc, parentTagName); err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "标签 «"+tagName+"» 已添加")
}

// HandleUpdateTag responds to PUT /api/tags/:id.
// Reads tag_name, description, parent_tag_name from form data.
func (rt *Router) HandleUpdateTag(c *gin.Context) {
	id, ok := parseUintParam(c, "id", "无效的ID")
	if !ok {
		return
	}
	name := c.PostForm("tag_name")
	var desc *string
	if v, ok := c.GetPostForm("description"); ok {
		desc = &v
	}
	var parentName *string
	if v, ok := c.GetPostForm("parent_tag_name"); ok {
		parentName = &v
	}
	if _, err := rt.TagSvc.UpdateTag(id, name, desc, parentName); err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "标签 «"+name+"» 已更新")
}

// HandleRemoveTag responds to DELETE /api/tags/:id.
// Verifies the tag exists, then removes it by ID.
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
	if tag == nil {
		respondNotFound(c, "标签不存在")
		return
	}
	if err := rt.TagSvc.RemoveTagByID(id); err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "标签 «"+tag.TagName+"» 已删除")
}

// HandleListTagValues responds to GET /api/tags/values?tag_name=X.
func (rt *Router) HandleListTagValues(c *gin.Context) {
	tagName := c.Query("tag_name")
	if tagName == "" {
		respondErr(c, "缺少 tag_name 参数")
		return
	}
	values, err := rt.TagSvc.ListTagValues(tagName)
	if err != nil {
		respondServiceErr(c, err)
		return
	}

	type valItem struct {
		ID    uint   `json:"id"`
		Value string `json:"value"`
	}
	items := make([]valItem, 0, len(values))
	for _, v := range values {
		items = append(items, valItem{ID: v.ValueID, Value: v.Value})
	}

	respondOK(c, "ok", map[string]any{"values": items})
}

// HandleListTagValuesBatch responds to GET /api/tags/values/batch?ids=1,2,3.
// Values are keyed by tag id: nested tag names repeat across parents, so a name
// key could not say which tag a preset belongs to.
func (rt *Router) HandleListTagValuesBatch(c *gin.Context) {
	idsParam := c.Query("ids")
	if idsParam == "" {
		respondErr(c, "缺少 ids 参数")
		return
	}
	var ids []uint
	for _, part := range strings.Split(idsParam, ",") {
		id, err := strconv.ParseUint(strings.TrimSpace(part), 10, 64)
		if err != nil || id == 0 {
			respondErr(c, "ids 必须是逗号分隔的正整数标签 ID")
			return
		}
		ids = append(ids, uint(id))
	}

	result, err := rt.TagSvc.ListTagValuesBatch(ids)
	if err != nil {
		respondServiceErr(c, err)
		return
	}

	type valItem struct {
		ID    uint   `json:"id"`
		Value string `json:"value"`
	}
	valuesMap := make(map[uint][]valItem, len(result))
	for tagID, vals := range result {
		items := make([]valItem, 0, len(vals))
		for _, v := range vals {
			items = append(items, valItem{ID: v.ValueID, Value: v.Value})
		}
		valuesMap[tagID] = items
	}

	respondOK(c, "ok", map[string]any{"values": valuesMap})
}

// HandleAddTagValue responds to POST /api/tags/values.
// Reads tag_name and value from form data.
func (rt *Router) HandleAddTagValue(c *gin.Context) {
	tagName := c.PostForm("tag_name")
	val := c.PostForm("value")
	if tagName == "" || val == "" {
		respondErr(c, "标签名和值不能为空")
		return
	}
	if _, err := rt.TagSvc.AddTagValue(tagName, val); err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "值 «"+val+"» 已添加")
}

// HandleRemoveTagValue responds to DELETE /api/tags/values.
// Reads tag_name and value from the URL query.
func (rt *Router) HandleRemoveTagValue(c *gin.Context) {
	tagName := c.Query("tag_name")
	val := c.Query("value")
	if tagName == "" || val == "" {
		respondErr(c, "标签名和值不能为空")
		return
	}
	if err := rt.TagSvc.RemoveTagValue(tagName, val); err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "值 «"+val+"» 已删除")
}
