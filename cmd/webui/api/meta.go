package api

import "github.com/gin-gonic/gin"

// HandleMeta 提供前端渲染所需的运行时元信息（当前仅版本号），
// 版本经 /api/meta 端点供数。
func (rt *Router) HandleMeta(c *gin.Context) {
	respondOK(c, "ok", map[string]any{
		"meta": gin.H{
			"core_version":  rt.CoreVersion,
			"webui_version": rt.WebuiVersion,
		},
	})
}
