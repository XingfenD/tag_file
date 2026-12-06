package api

import "github.com/gin-gonic/gin"

// HandleMeta 暴露前端渲染所需的运行时元信息（当前仅版本号），
// 使模板层无需注入任何 window.* 全局或直出数据。
func (rt *Router) HandleMeta(c *gin.Context) {
	respondOK(c, "ok", map[string]any{
		"meta": gin.H{
			"core_version":  rt.CoreVersion,
			"webui_version": rt.WebuiVersion,
		},
	})
}
