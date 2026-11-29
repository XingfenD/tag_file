package api

import "github.com/gin-gonic/gin"

// HandleTagFile responds to POST /api/files/tag.
// Tags a file. If group_id is provided, tags to that group instead of default.
func (rt *Router) HandleTagFile(c *gin.Context) {
	filePath := c.PostForm("file_path")
	tagValue := c.PostForm("tag_value")

	if filePath == "" {
		respondErr(c, "无效的文件路径")
		return
	}

	tagID, ok := parseUintForm(c, "tag_id", "无效的标签ID")
	if !ok {
		return
	}

	var err error
	if c.PostForm("group_id") != "" {
		gid, ok := parseUintForm(c, "group_id", "无效的标签组ID")
		if !ok {
			return
		}
		err = rt.FileSvc.TagFileToGroup(filePath, tagID, tagValue, gid)
	} else {
		err = rt.FileSvc.TagFile(filePath, tagID, tagValue)
	}
	if err != nil {
		respondErr(c, err.Error())
		return
	}
	respondOK(c, "标签已添加")
}

// HandleUntagFile responds to DELETE /api/files/tag.
// Removes a tag from a file. If group_id is provided, removes from that group.
func (rt *Router) HandleUntagFile(c *gin.Context) {
	filePath := c.Query("file_path")
	tagValue := c.Query("tag_value")

	if filePath == "" {
		respondErr(c, "无效的文件路径")
		return
	}

	tagID, ok := parseUintQuery(c, "tag_id", "无效的标签ID")
	if !ok {
		return
	}

	var err error
	if c.Query("group_id") != "" {
		gid, ok := parseUintQuery(c, "group_id", "无效的标签组ID")
		if !ok {
			return
		}
		err = rt.FileSvc.UntagFileFromGroup(filePath, tagID, tagValue, gid)
	} else {
		err = rt.FileSvc.UntagFile(filePath, tagID, tagValue)
	}
	if err != nil {
		respondErr(c, err.Error())
		return
	}
	respondOK(c, "标签已移除")
}

// HandleUpdateTagValue responds to PUT /api/files/tag.
// Updates the value of a file-tag association by its ID.
func (rt *Router) HandleUpdateTagValue(c *gin.Context) {
	ftID, ok := parseUintForm(c, "id", "无效的ID")
	if !ok {
		return
	}
	val := c.PostForm("value")
	if err := rt.FileSvc.UpdateTagValue(ftID, val); err != nil {
		respondErr(c, err.Error())
		return
	}
	respondOK(c, "标签值已更新")
}
