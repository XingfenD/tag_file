// Package api provides the JSON data layer for the TagFile Web UI.
// It exposes RESTful /api/... endpoints consumed by frontend JavaScript.
package api

import (
	"log"
	"net/http"
	"strconv"
	"strings"

	aiSvc "github.com/XingfenD/tag_file/internal/service/ai"
	categorySvc "github.com/XingfenD/tag_file/internal/service/category"
	configSvc "github.com/XingfenD/tag_file/internal/service/config"
	exportSvc "github.com/XingfenD/tag_file/internal/service/export"
	fileSvc "github.com/XingfenD/tag_file/internal/service/file"
	searchSvc "github.com/XingfenD/tag_file/internal/service/search"
	"github.com/XingfenD/tag_file/internal/service/serr"
	tagSvc "github.com/XingfenD/tag_file/internal/service/tag"
	"github.com/gin-gonic/gin"
)

// Pagination defaults owned by the API layer; search publishes its pair to the UI.
const (
	defaultPageSize           = 10
	searchDefaultPageSize     = 20
	searchMaxPageSize         = 100
	aiTaskPageSize            = 5
	aiSuggestionGroupPageSize = 10
)

type Pagination struct {
	Page       int   `json:"page"`
	Total      int64 `json:"total"`
	TotalPages int   `json:"total_pages"`
	HasPrev    bool  `json:"has_prev"`
	HasNext    bool  `json:"has_next"`
	PrevPage   int   `json:"prev_page"`
	NextPage   int   `json:"next_page"`
}

type Router struct {
	CategorySvc  *categorySvc.Service
	TagSvc       *tagSvc.Service
	FileSvc      *fileSvc.Service
	SearchSvc    *searchSvc.Service
	ConfigSvc    *configSvc.Service
	ExportSvc    *exportSvc.Service
	AISvc        *aiSvc.Service
	CoreVersion  string
	WebuiVersion string
}

func NewRouter(
	cs *categorySvc.Service,
	ts *tagSvc.Service,
	fs *fileSvc.Service,
	ss *searchSvc.Service,
	cfs *configSvc.Service,
	es *exportSvc.Service,
	as *aiSvc.Service,
	coreVersion string,
	webuiVersion string,
) *Router {
	return &Router{
		CategorySvc:  cs,
		TagSvc:       ts,
		FileSvc:      fs,
		SearchSvc:    ss,
		ConfigSvc:    cfs,
		ExportSvc:    es,
		AISvc:        as,
		CoreVersion:  coreVersion,
		WebuiVersion: webuiVersion,
	}
}

func (rt *Router) RegisterRoutes(api *gin.RouterGroup) {
	api.GET("/stats", rt.HandleStats)

	api.GET("/meta", rt.HandleMeta)

	cats := api.Group("/categories")
	{
		cats.GET("", rt.HandleListCategories)
		cats.POST("", rt.HandleAddCategory)
		cats.PUT("/:id", rt.HandleUpdateCategory)
		cats.DELETE("/:id", rt.HandleRemoveCategory)
	}

	tags := api.Group("/tags")
	{
		tags.GET("", rt.HandleListTags)
		tags.POST("", rt.HandleAddTag)
		tags.PUT("/:id", rt.HandleUpdateTag)
		tags.DELETE("/:id", rt.HandleRemoveTag)
		tags.GET("/values/batch", rt.HandleListTagValuesBatch)
		tags.GET("/values", rt.HandleListTagValues)
		tags.POST("/values", rt.HandleAddTagValue)
		tags.DELETE("/values", rt.HandleRemoveTagValue)
	}

	files := api.Group("/files")
	{
		files.GET("", rt.HandleFileTree)
		files.GET("/dirs", rt.HandleListDirs)
		files.GET("/expand", rt.HandleExpandDir)
		files.GET("/random", rt.HandleFileRandom)
		files.POST("/scan", rt.HandleScanFiles)
		files.POST("/import", rt.HandleImportFile)
		files.GET("/detail/*path", rt.HandleFileDetail)
		files.GET("/raw/:id", rt.HandleFileRaw)
		files.GET("/thumb/:id", rt.HandleFileThumb)
		files.POST("/done", rt.HandleFileDone)
		files.POST("/tag", rt.HandleTagFile)
		files.DELETE("/tag", rt.HandleUntagFile)
		files.PUT("/tag", rt.HandleUpdateTagValue)
		files.POST("/group", rt.HandleAddGroup)
		files.DELETE("/group/:id", rt.HandleRemoveGroup)
		files.PUT("/group/:id", rt.HandleRenameGroup)
		files.PUT("/rename", rt.HandleRenameFile)
	}

	cfg := api.Group("/config")
	{
		cfg.GET("/schema", rt.HandleConfigSchema)
		cfg.POST("/group", rt.HandleSetConfigGroup)
	}

	ai := api.Group("/ai")
	{
		ai.POST("/tasks", rt.HandleEnqueueAITasks)
		ai.GET("/tasks", rt.HandleListAITasks)
		ai.POST("/tasks/:id/retry", rt.HandleRetryAITask)
		ai.POST("/tasks/:id/refine", rt.HandleRefineAITask)
		ai.GET("/tasks/:id/raw", rt.HandleAITaskRaw)
		ai.DELETE("/tasks/:id", rt.HandleDeleteAITask)
		ai.GET("/suggestions", rt.HandleListAISuggestions)
		ai.GET("/media/exts", rt.HandleMediaExts)
		ai.GET("/schema", rt.HandleAISchema)
		ai.PUT("/suggestions/:id", rt.HandleUpdateAISuggestion)
		ai.POST("/suggestions/approve", rt.HandleApproveAISuggestions)
		ai.POST("/suggestions/reject", rt.HandleRejectAISuggestions)
		ai.GET("/events", rt.HandleAIEvents)
	}

	api.GET("/export", rt.HandleExport)
	api.POST("/search", rt.HandleSearch)
	api.GET("/search/schema", rt.HandleSearchSchema)
}

func respondOK(c *gin.Context, msg string, extra ...map[string]any) {
	respondStatus(c, msg, true, http.StatusOK, extra...)
}

func respondErr(c *gin.Context, msg string, extra ...map[string]any) {
	respondStatus(c, msg, false, http.StatusBadRequest, extra...)
}

func respondNotFound(c *gin.Context, msg string, extra ...map[string]any) {
	respondStatus(c, msg, false, http.StatusNotFound, extra...)
}

func respondConflict(c *gin.Context, msg string, extra ...map[string]any) {
	respondStatus(c, msg, false, http.StatusConflict, extra...)
}

func respondInternalErr(c *gin.Context, msg string, extra ...map[string]any) {
	respondStatus(c, msg, false, http.StatusInternalServerError, extra...)
}

func respondServiceErr(c *gin.Context, err error) {
	kind, msg, ok := serr.Classify(err)
	if !ok {
		log.Printf("[api] %s %s: internal error: %v", c.Request.Method, c.Request.URL.Path, err)
		respondInternalErr(c, serr.InternalMessage)
		return
	}
	switch kind {
	case serr.NotFound:
		respondNotFound(c, msg)
	case serr.Conflict:
		respondConflict(c, msg)
	case serr.Invalid:
		respondErr(c, msg)
	default:
		log.Printf("[api] %s %s: unclassified error kind: %v", c.Request.Method, c.Request.URL.Path, err)
		respondInternalErr(c, serr.InternalMessage)
	}
}

func respondStatus(c *gin.Context, msg string, ok bool, status int, extra ...map[string]any) {
	resp := map[string]any{"ok": ok, "msg": msg}
	for _, m := range extra {
		for k, v := range m {
			resp[k] = v
		}
	}
	c.JSON(status, resp)
}

// parseIDs parses raw id strings, capping the result at max.
func parseIDs(raws []string, max int) []uint {
	ids := make([]uint, 0, len(raws))
	for _, raw := range raws {
		n, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
		if err != nil || n == 0 {
			continue
		}
		ids = append(ids, uint(n))
		if len(ids) >= max {
			break
		}
	}
	return ids
}

func parseIDQuery(c *gin.Context, key, emptyMsg, badMsg string) ([]uint, bool) {
	raw := c.Query(key)
	if raw == "" {
		respondErr(c, emptyMsg)
		return nil, false
	}
	parts := strings.Split(raw, ",")
	ids := parseIDs(parts, len(parts))
	if len(ids) != len(parts) {
		respondErr(c, badMsg)
		return nil, false
	}
	return ids, true
}

// optionalFormPtr reads a form field whose presence (not emptiness) marks
// the caller's intent; it returns nil when the key is absent.
func optionalFormPtr(c *gin.Context, name string) *string {
	if v, ok := c.GetPostForm(name); ok {
		return &v
	}
	return nil
}

func parseUintParam(c *gin.Context, name, errMsg string) (uint, bool) {
	return parseUintValue(c.Param(name), c, errMsg)
}

func parseUintForm(c *gin.Context, name, errMsg string) (uint, bool) {
	return parseUintValue(c.PostForm(name), c, errMsg)
}

func parseUintQuery(c *gin.Context, name, errMsg string) (uint, bool) {
	return parseUintValue(c.Query(name), c, errMsg)
}

func optionalUintQuery(c *gin.Context, name, errMsg string) (uint, bool) {
	n, ok := parseOptionalUint(c.Query(name))
	if !ok {
		respondErr(c, errMsg)
	}
	return n, ok
}

func optionalUintForm(c *gin.Context, name, errMsg string) (uint, bool) {
	n, ok := parseOptionalUint(c.PostForm(name))
	if !ok {
		respondErr(c, errMsg)
	}
	return n, ok
}

// optionalUintFormPtr reads a form field whose presence (not emptiness) marks
// the caller's intent: nil when absent, otherwise the parsed value, where 0 is
// a meaningful answer (move to root) rather than "unset".
func optionalUintFormPtr(c *gin.Context, name, errMsg string) (*uint, bool) {
	raw, present := c.GetPostForm(name)
	if !present {
		return nil, true
	}
	n, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		respondErr(c, errMsg)
		return nil, false
	}
	value := uint(n)
	return &value, true
}

func parseOptionalUint(raw string) (uint, bool) {
	if raw == "" {
		return 0, true
	}
	n, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || n == 0 {
		return 0, false
	}
	return uint(n), true
}

func parseUintValue(raw string, c *gin.Context, errMsg string) (uint, bool) {
	n, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || n == 0 {
		respondErr(c, errMsg)
		return 0, false
	}
	return uint(n), true
}

func parsePage(c *gin.Context) int {
	return parsePageValue(c.Query("page"))
}

func parsePageValue(raw string) int {
	page, _ := strconv.Atoi(raw)
	if page < 1 {
		return 1
	}
	return page
}

// loadPaged reads one page and, when clamping moved the requested page, reads
// the moved-to page too so the response is never an empty page the client would
// immediately request again.
func loadPaged[T any](page, pageSize int, load func(offset, limit int) ([]T, int64, error)) ([]T, Pagination, error) {
	rows, total, err := load((page-1)*pageSize, pageSize)
	if err != nil {
		return nil, Pagination{}, err
	}
	pg := computePagination(total, page, pageSize)
	if pg.Page != page {
		rows, total, err = load((pg.Page-1)*pageSize, pageSize)
		if err != nil {
			return nil, Pagination{}, err
		}
		pg = computePagination(total, pg.Page, pageSize)
	}
	return rows, pg, nil
}

func computePagination(total int64, page, pageSize int) Pagination {
	if pageSize < 1 {
		pageSize = defaultPageSize
	}
	totalPages := int(total) / pageSize
	if int(total)%pageSize > 0 {
		totalPages++
	}
	if page > totalPages {
		page = totalPages
	}
	/* 空结果只有"第 1 页"讲得通：page>1 且 totalPages=0 会同时给出 HasPrev 与
	   不存在的下一页，loadPaged 也等不到夹页后的重读。 */
	if page < 1 {
		page = 1
	}
	return newPagination(page, total, totalPages)
}

func newPagination(page int, total int64, totalPages int) Pagination {
	return Pagination{
		Page:       page,
		Total:      total,
		TotalPages: totalPages,
		HasPrev:    page > 1,
		HasNext:    page < totalPages,
		PrevPage:   page - 1,
		NextPage:   page + 1,
	}
}
