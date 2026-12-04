package api

import (
	"errors"
	"sort"

	configSvc "github.com/XingfenD/tag_file/internal/service/config"
	"github.com/gin-gonic/gin"
)

// HandleSetConfigGroup responds to POST /api/config/group.
// Whole-group save: every form key except group goes to the service, which
// reports unknown keys itself — the HTTP layer does not filter by block.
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
	// Multipart values live only in MultipartForm.Value (PostForm stays empty);
	// c.PostForm("group") already triggered the parse, so collect both sources.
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

// fieldFailure is one key's validation reason from a failed group save,
// returned sorted by key.
type fieldFailure struct {
	Key string `json:"key"`
	Msg string `json:"msg"`
}

// HandleConfigSchema responds to GET /api/config/schema.
// The service projects blocks, current values, redaction state and rules in
// one pass; the HTTP layer only wraps the response.
func (rt *Router) HandleConfigSchema(c *gin.Context) {
	blocks, err := rt.ConfigSvc.SchemaView()
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "ok", map[string]any{"blocks": blocks})
}
