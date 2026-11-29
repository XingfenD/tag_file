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

// HandleFileGroups responds to GET /api/files/groups/*path.
func (rt *Router) HandleFileGroups(c *gin.Context) {
	filePath := wildcardPathParam(c)
	if filePath == "" {
		respondErr(c, "无效的文件路径")
		return
	}

	groupsWithCounts, err := rt.FileSvc.ListGroupsWithCounts(filePath)
	if err != nil {
		respondServiceErr(c, err)
		return
	}

	groupItems := make([]GroupItem, 0, len(groupsWithCounts))
	for _, gc := range groupsWithCounts {
		groupItems = append(groupItems, GroupItem{
			ID:        gc.Group.GroupID,
			Name:      gc.Group.GroupName,
			IsDefault: gc.Group.IsDefault,
			TagCount:  gc.TagCount,
		})
	}

	respondOK(c, "ok", map[string]any{"groups": groupItems})
}

// HandleAddGroup responds to POST /api/files/group.
// Creates a new tag group for a file.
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
	respondOK(c, "标签组 «"+groupName+"» 已创建", map[string]any{
		"group": map[string]any{
			"id":         group.GroupID,
			"name":       group.GroupName,
			"is_default": false,
		},
	})
}

// HandleRemoveGroup responds to DELETE /api/files/group/:id.
// Deletes a tag group. File path comes from the URL query.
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

// HandleRenameGroup responds to PUT /api/files/group/:id.
// Renames a tag group. File path and new name come from form data.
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
	respondOK(c, "标签组已重命名", map[string]any{
		"group_id": groupID, "group_name": newName,
	})
}
