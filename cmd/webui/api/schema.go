package api

import (
	aiSvc "github.com/XingfenD/tag_file/internal/service/ai"
	searchSvc "github.com/XingfenD/tag_file/internal/service/search"
	"github.com/gin-gonic/gin"
)

// HandleSearchSchema serves the builder contract; UI labels stay frontend
// mappings over these keys.
func (rt *Router) HandleSearchSchema(c *gin.Context) {
	respondOK(c, "ok", map[string]any{
		"types": searchSvc.Schema(),
	})
}

func (rt *Router) HandleAISchema(c *gin.Context) {
	respondOK(c, "ok", map[string]any{
		"task_statuses":   aiSvc.TaskStatuses(),
		"ai_statuses":     aiSvc.AIStatuses(),
		"refine_statuses": aiSvc.RefineStatuses(),
	})
}
