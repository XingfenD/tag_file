package api

import (
	"github.com/gin-gonic/gin"
)

// HandleStats responds to GET /api/stats with aggregate console counts.
func (rt *Router) HandleStats(c *gin.Context) {
	files, done, err := rt.FileSvc.CountFiles()
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	categories, err := rt.CategorySvc.CountCategories()
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	tags, err := rt.TagSvc.CountTags()
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	configs, err := rt.ConfigSvc.Count()
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	pending, err := rt.AISvc.PendingSuggestionCount()
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	running, err := rt.AISvc.RunningTaskCount()
	if err != nil {
		respondServiceErr(c, err)
		return
	}

	respondOK(c, "ok", map[string]any{
		"stats": map[string]any{
			"files":               files,
			"done_files":          done,
			"categories":          categories,
			"tags":                tags,
			"configs":             configs,
			"pending_suggestions": pending,
			"running_tasks":       running,
		},
	})
}
