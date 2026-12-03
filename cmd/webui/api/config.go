package api

import (
	"errors"
	"sort"

	configSvc "github.com/XingfenD/tag_file/internal/service/config"
	"github.com/gin-gonic/gin"
)

// HandleSetConfigGroup responds to POST /api/config/group.
// 整组保存：除 group 外的每个表单键都交给服务层，未知键由 SetGroup 报出来，
// 不再在 HTTP 层按块描述符静默丢弃。
func (rt *Router) HandleSetConfigGroup(c *gin.Context) {
	group := c.PostForm("group")
	if group == "" {
		respondErr(c, "缺少分组参数")
		return
	}

	values := make(map[string]string, len(c.Request.PostForm))
	collect := func(form map[string][]string) {
		for key, vals := range form {
			if key == "group" || len(vals) == 0 {
				continue
			}
			values[key] = vals[0]
		}
	}
	// multipart 的表单值只在 MultipartForm.Value 里，PostForm 为空；
	// c.PostForm("group") 已触发解析，这里把两边都收进来。
	collect(c.Request.PostForm)
	if c.Request.MultipartForm != nil {
		collect(c.Request.MultipartForm.Value)
	}

	if err := rt.ConfigSvc.SetGroup(group, values); err != nil {
		var verrs configSvc.ValidationErrors
		if errors.As(err, &verrs) {
			keys := make([]string, 0, len(verrs))
			for k := range verrs {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			failures := make([]fieldFailure, 0, len(keys))
			for _, k := range keys {
				failures = append(failures, fieldFailure{Key: k, Msg: verrs[k]})
			}
			respondErr(c, "配置校验失败", map[string]any{"failures": failures})
			return
		}
		respondServiceErr(c, err)
		return
	}

	respondOK(c, "分组 «"+rt.ConfigSvc.GroupTitle(group)+"» 已保存")
}

// fieldFailure 是整组保存失败时单个键的校验原因，按键排序后回传。
type fieldFailure struct {
	Key string `json:"key"`
	Msg string `json:"msg"`
}

// HandleConfigSchema responds to GET /api/config/schema.
// 服务层一次性投影出块、当前值、脱敏状态与规则，HTTP 层只做响应封装。
func (rt *Router) HandleConfigSchema(c *gin.Context) {
	blocks, err := rt.ConfigSvc.SchemaView()
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "ok", map[string]any{"blocks": blocks})
}
