package api

import (
	"github.com/gin-gonic/gin"
)

// HandleStats responds to GET /api/stats with the home console's aggregate
// counts. It exists so the console does not pull the whole file tree and
// recurse over it in the browser just to render six numbers.
func (rt *Router) HandleStats(c *gin.Context) {
	files, done, err := rt.FileSvc.CountFiles()
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	_, categories, err := rt.CategorySvc.ListCategories(0, 0)
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	_, tags, err := rt.TagSvc.ListTags("", 0, 0)
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	_, configs, err := rt.ConfigSvc.List(0, 0)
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
