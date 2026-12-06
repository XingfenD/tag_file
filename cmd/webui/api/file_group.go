package api

import (
	"github.com/gin-gonic/gin"
)

// GroupItem is the JSON representation of a tag group.
type GroupItem struct {
	ID        uint   `json:"id"`
	Name      string `json:"name"`
	IsDefault bool   `json:"is_default"`
	TagCount  int64  `json:"tag_count"`
}

func (rt *Router) HandleAddGroup(c *gin.Context) {
	filePath := c.PostForm("file_path")
	groupName := c.PostForm("group_name")
	if filePath == "" || groupName == "" {
		respondErr(c, "参数不完整")
		return
	}
	group, err := rt.FileSvc.CreateGroup(filePath, groupName)
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "标签组 «"+group.GroupName+"» 已创建")
}

// HandleRemoveGroup 删除标签组；file_path 走 URL query（DELETE 无请求体）。
func (rt *Router) HandleRemoveGroup(c *gin.Context) {
	filePath := c.Query("file_path")
	if filePath == "" {
		respondErr(c, "无效的文件路径")
		return
	}
	groupID, ok := parseUintParam(c, "id", "无效的标签组ID")
	if !ok {
		return
	}
	if err := rt.FileSvc.DeleteGroup(filePath, groupID); err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "标签组已删除")
}

// HandleRenameGroup 从表单读 file_path 与新名。
func (rt *Router) HandleRenameGroup(c *gin.Context) {
	filePath := c.PostForm("file_path")
	newName := c.PostForm("group_name")
	if filePath == "" {
		respondErr(c, "参数不完整")
		return
	}
	groupID, ok := parseUintParam(c, "id", "参数不完整")
	if !ok {
		return
	}
	if newName == "" {
		respondErr(c, "参数不完整")
		return
	}
	if err := rt.FileSvc.RenameGroup(filePath, groupID, newName); err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "标签组已重命名")
}
