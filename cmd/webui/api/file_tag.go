package api

import "github.com/gin-gonic/gin"

// HandleTagFile 打标；group_id 指定时挂到该组而非默认组。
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

	gid, ok := optionalUintForm(c, "group_id")
	if !ok {
		respondErr(c, "无效的标签组ID")
		return
	}
	var err error
	if gid != 0 {
		err = rt.FileSvc.TagFileToGroup(filePath, tagID, tagValue, gid)
	} else {
		err = rt.FileSvc.TagFile(filePath, tagID, tagValue)
	}
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "标签已添加")
}

// HandleUntagFile 去标；group_id 选择非默认组，其余定位参数走 query。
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

	gid, ok := optionalUintQuery(c, "group_id")
	if !ok {
		respondErr(c, "无效的标签组ID")
		return
	}
	var err error
	if gid != 0 {
		err = rt.FileSvc.UntagFileFromGroup(filePath, tagID, tagValue, gid)
	} else {
		err = rt.FileSvc.UntagFile(filePath, tagID, tagValue)
	}
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "标签已移除")
}

// HandleUpdateTagValue 重写单条文件-标签关联的值文本（TagGroupTag.TagValue）；标签的预置值字典（TagValue 行）不受影响。
func (rt *Router) HandleUpdateTagValue(c *gin.Context) {
	ftID, ok := parseUintForm(c, "id", "无效的ID")
	if !ok {
		return
	}
	val := c.PostForm("value")
	if err := rt.FileSvc.UpdateTagValue(ftID, val); err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "标签值已更新")
}
