package api

import (
	"github.com/XingfenD/tag_file/internal/constant"
	aiSvc "github.com/XingfenD/tag_file/internal/service/ai"
	searchSvc "github.com/XingfenD/tag_file/internal/service/search"
	"github.com/gin-gonic/gin"
)

// HandleSearchSchema serves the builder contract; UI labels stay frontend
// mappings over these keys.
func (rt *Router) HandleSearchSchema(c *gin.Context) {
	respondOK(c, "ok", map[string]any{
		"types": searchSvc.Schema(),
		"limits": map[string]int{
			"max_depth": constant.SearchMaxDepth,
			"max_terms": constant.SearchMaxTerms,
			"max_rows":  constant.SearchMaxRows,
		},
		"pagination": map[string]int{
			"default_page_size": searchDefaultPageSize,
			"max_page_size":     searchMaxPageSize,
		},
	})
}

func (rt *Router) HandleAISchema(c *gin.Context) {
	respondOK(c, "ok", map[string]any{
		"task_statuses":   aiSvc.TaskStatuses(),
		"ai_statuses":     aiSvc.AIStatuses(),
		"refine_statuses": aiSvc.RefineStatuses(),
	})
}
