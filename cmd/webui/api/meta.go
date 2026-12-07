package api

import "github.com/gin-gonic/gin"

func (rt *Router) HandleMeta(c *gin.Context) {
	respondOK(c, "ok", map[string]any{
		"meta": gin.H{
			"core_version":  rt.CoreVersion,
			"webui_version": rt.WebuiVersion,
		},
	})
}
