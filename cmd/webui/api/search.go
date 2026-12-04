package api

import (
	"encoding/json"
	"strconv"

	searchSvc "github.com/XingfenD/tag_file/internal/service/search"
	"github.com/gin-gonic/gin"
)

// SearchResultItem is a single search result: file + its default-group tags.
type SearchResultItem struct {
	File FileItem        `json:"file"`
	Tags []SearchTagItem `json:"tags"`
}

// SearchTagItem is a matched tag on a search result. The page renders the tag
// path only; a search hit carries no association id, value or category, so
// the payload does not fake them.
type SearchTagItem struct {
	Path string `json:"tag_path"`
}

// HandleSearch responds to POST /api/search.
// Accepts query (JSON string of SearchQuery), page, page_size.
func (rt *Router) HandleSearch(c *gin.Context) {
	queryStr := c.PostForm("query")
	if queryStr == "" {
		respondErr(c, "缺少 query 参数")
		return
	}

	var query searchSvc.SearchQuery
	if err := json.Unmarshal([]byte(queryStr), &query); err != nil {
		respondErr(c, "无效的查询格式: "+err.Error())
		return
	}

	page := parsePageForm(c)
	pageSize, _ := strconv.Atoi(c.PostForm("page_size"))
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	pageResults, pg, err := loadPaged(page, pageSize, func(offset, limit int) ([]searchSvc.FileWithTags, int64, error) {
		return rt.SearchSvc.SearchByQueryPaged(query, offset, limit)
	})
	if err != nil {
		respondServiceErr(c, err)
		return
	}

	var allTagIDs []uint
	for _, r := range pageResults {
		for _, t := range r.Tags {
			allTagIDs = append(allTagIDs, t.TagID)
		}
	}
	paths := rt.TagSvc.TagPathsByIDs(allTagIDs)

	items := make([]SearchResultItem, 0, len(pageResults))
	for _, r := range pageResults {
		fi := fileItemOf(r.File)
		tagItems := make([]SearchTagItem, 0, len(r.Tags))
		for _, t := range r.Tags {
			tagItems = append(tagItems, SearchTagItem{Path: paths[t.TagID]})
		}
		items = append(items, SearchResultItem{File: fi, Tags: tagItems})
	}

	respondOK(c, "ok", map[string]any{
		"results":    items,
		"pagination": pg,
	})
}
