package api

import (
	aiSvc "github.com/XingfenD/tag_file/internal/service/ai"
	searchSvc "github.com/XingfenD/tag_file/internal/service/search"
	"github.com/gin-gonic/gin"
)

// HandleSearchSchema serves the builder contract (types and their legal ops,
// in display order); UI labels stay frontend-side mappings over these keys.
func (rt *Router) HandleSearchSchema(c *gin.Context) {
	respondOK(c, "ok", map[string]any{
		"types": searchSvc.Schema(),
	})
}

// HandleAISchema serves the AI status enumerations the badge/task UIs branch
// on; the frontend renders only server-declared keys.
func (rt *Router) HandleAISchema(c *gin.Context) {
	respondOK(c, "ok", map[string]any{
		"task_statuses":   aiSvc.TaskStatuses(),
		"ai_statuses":     aiSvc.AIStatuses(),
		"refine_statuses": aiSvc.RefineStatuses(),
	})
}
