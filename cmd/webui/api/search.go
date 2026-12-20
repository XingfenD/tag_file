package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/XingfenD/tag_file/internal/constant"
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

type SearchRequest struct {
	Query    *searchSvc.SearchQuery `json:"query"`
	Page     int                    `json:"page"`
	PageSize int                    `json:"page_size"`
}

func (rt *Router) HandleSearch(c *gin.Context) {
	var req SearchRequest
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, constant.SearchRequestBodyMaxBytes)
	if err := json.NewDecoder(c.Request.Body).Decode(&req); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			respondErr(c, "请求体过大")
		} else if err == io.EOF {
			respondErr(c, "缺少 query 参数")
		} else {
			respondErr(c, "无效的查询格式")
		}
		return
	}
	if req.Query == nil {
		respondErr(c, "缺少 query 参数")
		return
	}

	page := req.Page
	if page < 1 {
		page = 1
	}
	pageSize := req.PageSize
	if pageSize < 1 || pageSize > searchMaxPageSize {
		pageSize = searchDefaultPageSize
	}

	pageResults, pg, err := loadPaged(page, pageSize, func(offset, limit int) ([]searchSvc.FileWithTags, int64, error) {
		return rt.SearchSvc.SearchByQueryPaged(*req.Query, offset, limit)
	})
	if err != nil {
		respondServiceErr(c, err)
		return
	}

	seenTags := make(map[uint]bool)
	var allTagIDs []uint
	for _, r := range pageResults {
		for _, t := range r.Tags {
			if seenTags[t.TagID] {
				continue
			}
			seenTags[t.TagID] = true
			allTagIDs = append(allTagIDs, t.TagID)
		}
	}
	paths, err := rt.TagSvc.TagPathsByIDs(allTagIDs)
	if err != nil {
		respondServiceErr(c, err)
		return
	}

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
