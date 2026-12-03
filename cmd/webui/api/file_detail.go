package api

import (
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/XingfenD/tag_file/internal/model"
	aiSvc "github.com/XingfenD/tag_file/internal/service/ai"
	"github.com/XingfenD/tag_file/pkg/mediamime"
	"github.com/gin-gonic/gin"
)

// FileItem is the JSON representation of an indexed file.
// AIStatus is the derived AI tagging label (running/failed/pending/approved);
// a file that has never been recognised has no status and omits the key.
type FileItem struct {
	ID       uint   `json:"id"`
	Path     string `json:"path"`
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	Type     string `json:"type"`
	TagCnt   int    `json:"tag_cnt"`
	TagDone  bool   `json:"tag_done"`
	AIStatus string `json:"ai_status,omitempty"`
}

// FileTagItem is the JSON representation of a tag applied to a file.
type FileTagItem struct {
	ID       uint   `json:"id"`
	TagID    uint   `json:"tag_id"`
	TagName  string `json:"tag_name"`
	TagPath  string `json:"tag_path"`
	Value    string `json:"value"`
	Category string `json:"category"`
}

// FileDetailData is the full detail response for a single file.
// PendingSuggestions is always an array (empty when the file has none), so
// the workbench can branch on length alone.
type FileDetailData struct {
	File               FileItem           `json:"file"`
	MediaType          string             `json:"media_type"`
	VideoPlayable      bool               `json:"video_playable"`
	Groups             []GroupItem        `json:"groups"`
	Tags               []FileTagItem      `json:"tags"`
	PendingSuggestions []AISuggestionItem `json:"pending_suggestions"`
	Pagination         Pagination         `json:"pagination,omitempty"`
}

var playableVideoTypes = map[string]bool{
	"video/mp4":  true,
	"video/webm": true,
	"video/ogg":  true,
	"video/ogv":  true,
}

func isPlayableVideo(fileType string) bool {
	return playableVideoTypes[fileType]
}

// maxRandomExclude bounds the already-shown id list a client may send.
const maxRandomExclude = 500

// parseIDList reads a comma-separated id query param, ignoring malformed and
// non-positive entries and capping the result length.
func parseIDList(param string, max int) []uint {
	if param == "" {
		return nil
	}
	parts := strings.Split(param, ",")
	ids := make([]uint, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.ParseUint(strings.TrimSpace(p), 10, 64)
		if err != nil || n == 0 {
			continue
		}
		ids = append(ids, uint(n))
		if len(ids) >= max {
			break
		}
	}
	return ids
}

// wildcardPathParam returns a gin wildcard path without the leading slash.
// For /*path routes c.Param("path") includes a leading "/", while indexed file
// paths are stored without one. It also preserves the URL-unescape behavior
// used before the gin migration.
func wildcardPathParam(c *gin.Context) string {
	raw := strings.TrimPrefix(c.Param("path"), "/")
	if filePath, err := url.PathUnescape(raw); err == nil {
		return filePath
	}
	return raw
}

// HandleFileRandom responds to GET /api/files/random?scope=todo&exclude=1,2,3.
// Draws one indexed file for tagging, skipping the ids already shown.
func (rt *Router) HandleFileRandom(c *gin.Context) {
	pick, err := rt.FileSvc.RandomFile(c.Query("scope"), parseIDList(c.Query("exclude"), maxRandomExclude))
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	if pick == nil {
		respondOK(c, "没有可推荐的文件", map[string]any{"file": nil})
		return
	}

	f := pick.File
	respondOK(c, "ok", map[string]any{
		"file": FileItem{
			ID:      f.FileID,
			Path:    f.FilePath,
			Name:    f.FileName,
			Size:    f.FileSize,
			Type:    f.FileType,
			TagCnt:  f.TagCnt,
			TagDone: f.TagDone,
		},
		"pool_total": pick.Total,
		"remaining":  pick.Remaining,
		"exhausted":  pick.Exhausted,
	})
}

// HandleFileDetail responds to GET /api/files/detail/*path.
// Returns full file detail including groups and tags.
func (rt *Router) HandleFileDetail(c *gin.Context) {
	filePath := wildcardPathParam(c)
	if filePath == "" {
		respondErr(c, "无效的文件路径")
		return
	}

	file, err := rt.FileSvc.FindByPath(filePath)
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	if file == nil {
		respondNotFound(c, fmt.Sprintf("文件 '%s' 未注册", filePath))
		return
	}

	// Groups (single query with tag counts)
	groupsWithCounts, err := rt.FileSvc.ListGroupsWithCounts(filePath)
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	selectedGroupID, _ := optionalUintQuery(c, "group_id")
	if selectedGroupID == 0 && len(groupsWithCounts) > 0 {
		selectedGroupID = groupsWithCounts[0].Group.GroupID
	}

	page := 1
	if raw := c.Query("page"); raw != "" {
		n, convErr := strconv.Atoi(raw)
		if convErr != nil || n < 1 {
			respondErr(c, "无效的页码")
			return
		}
		page = n
	}
	pageSize := 10

	// File tags for selected group
	var fileTags []model.TagGroupTag
	var ftTotal int64
	if selectedGroupID > 0 {
		fileTags, ftTotal, err = rt.FileSvc.ListFileTagsByGroup(filePath, selectedGroupID, (page-1)*pageSize, pageSize)
		if err != nil {
			respondServiceErr(c, err)
			return
		}
	}
	pg := computePagination(ftTotal, page, pageSize)

	fileTagIDs := make([]uint, 0, len(fileTags))
	for _, ft := range fileTags {
		fileTagIDs = append(fileTagIDs, ft.Tag.TagID)
	}
	paths := rt.TagSvc.TagPathsByIDs(fileTagIDs)

	tagItems := make([]FileTagItem, 0, len(fileTags))
	for _, ft := range fileTags {
		tagPath := paths[ft.Tag.TagID]
		tagItems = append(tagItems, FileTagItem{
			ID:       ft.ID,
			TagID:    ft.Tag.TagID,
			TagName:  ft.Tag.TagName,
			TagPath:  tagPath,
			Value:    ft.TagValue,
			Category: ft.Tag.Category.CategoryName,
		})
	}

	// Group items with tag counts
	groupItems := make([]GroupItem, 0, len(groupsWithCounts))
	for _, gc := range groupsWithCounts {
		groupItems = append(groupItems, GroupItem{
			ID:        gc.Group.GroupID,
			Name:      gc.Group.GroupName,
			IsDefault: gc.Group.IsDefault,
			TagCount:  gc.TagCount,
		})
	}

	mediaType := mediamime.MediaKind(file.FileType)
	videoPlayable := isPlayableVideo(file.FileType)

	aiStatus, err := rt.AISvc.FileStatuses([]uint{file.FileID})
	if err != nil {
		respondServiceErr(c, err)
		return
	}

	// Pending proposals of this file only; other review states are done.
	pendingModels, err := rt.AISvc.ListSuggestionsByFileIDs(aiSvc.ReviewPending, "", []uint{file.FileID})
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	pendingItems, err := rt.suggestionItems(pendingModels)
	if err != nil {
		respondServiceErr(c, err)
		return
	}

	detail := FileDetailData{
		File: FileItem{
			ID:       file.FileID,
			Path:     file.FilePath,
			Name:     file.FileName,
			Size:     file.FileSize,
			Type:     file.FileType,
			TagCnt:   file.TagCnt,
			TagDone:  file.TagDone,
			AIStatus: aiStatus[file.FileID],
		},
		MediaType:          mediaType,
		VideoPlayable:      videoPlayable,
		Groups:             groupItems,
		Tags:               tagItems,
		PendingSuggestions: pendingItems,
		Pagination:         pg,
	}

	respondOK(c, "ok", map[string]any{"detail": detail})
}

// HandleFileRaw responds to GET /api/files/raw/:id.
// Serves the file content.
func (rt *Router) HandleFileRaw(c *gin.Context) {
	id, ok := parseUintParam(c, "id", "无效的文件ID")
	if !ok {
		return
	}

	f, err := rt.FileSvc.FindByID(id)
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	if f == nil {
		respondNotFound(c, "文件不存在")
		return
	}
	raw := f.FilePath
	if !filepath.IsAbs(raw) {
		raw = filepath.Join(rt.FileSvc.WorkspaceRoot(), raw)
	}
	c.File(raw)
}

// HandleScanFiles responds to POST /api/files/scan.
// Scans the given directory for new files.
func (rt *Router) HandleScanFiles(c *gin.Context) {
	dir := c.PostForm("dir")
	if dir == "" {
		dir = "."
	}
	result, err := rt.FileSvc.ScanDirectoryOptions(dir, true)
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	msg := fmt.Sprintf("扫描完成: 发现 %d 个文件, 新增 %d 个", result.FilesFound, result.FilesAdded)
	respondOK(c, msg)
}

// HandleImportFile responds to POST /api/files/import.
// Accepts a file upload or a path string.
func (rt *Router) HandleImportFile(c *gin.Context) {
	upload, header, upErr := c.Request.FormFile("file")
	if upErr == nil {
		defer upload.Close()
		// The upload is staged in the workspace, never in the process directory:
		// everything downstream (index, preview, export) resolves against it.
		dest := filepath.Join(rt.FileSvc.WorkspaceRoot(), filepath.Base(header.Filename))
		dst, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			if os.IsExist(err) {
				respondConflict(c, "目标文件已存在: "+filepath.Base(header.Filename))
				return
			}
			respondInternalErr(c, "创建文件失败: "+err.Error())
			return
		}
		if _, err := io.Copy(dst, upload); err != nil {
			dst.Close()
			os.Remove(dest)
			respondInternalErr(c, "写入文件失败: "+err.Error())
			return
		}
		if err := dst.Close(); err != nil {
			os.Remove(dest)
			respondInternalErr(c, "关闭文件失败: "+err.Error())
			return
		}
		file, err := rt.FileSvc.ImportFile(dest)
		if err != nil {
			os.Remove(dest)
			respondServiceErr(c, err)
			return
		}
		respondOK(c, "文件 «"+file.FileName+"» 已导入")
		return
	}

	path := c.PostForm("path")
	if path == "" {
		respondErr(c, "请选择文件或输入路径")
		return
	}
	file, err := rt.FileSvc.ImportFile(path)
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "文件 «"+file.FileName+"» 已导入")
}

// HandleFileDone responds to POST /api/files/done.
// Marks a file as tagging-done (or unmarks it when done=false).
func (rt *Router) HandleFileDone(c *gin.Context) {
	filePath := c.PostForm("file_path")
	if filePath == "" {
		respondErr(c, "无效的文件路径")
		return
	}
	done := c.PostForm("done") != "false"
	if _, err := rt.FileSvc.SetFileTagDone(filePath, done); err != nil {
		respondServiceErr(c, err)
		return
	}
	if done {
		respondOK(c, "已标记为打标完成")
	} else {
		respondOK(c, "已取消打标完成标记")
	}
}

// HandleRenameFile responds to PUT /api/files/rename.
// Renames a file on disk and updates the index.
func (rt *Router) HandleRenameFile(c *gin.Context) {
	filePath := c.PostForm("file_path")
	newName := c.PostForm("new_name")
	if filePath == "" || newName == "" {
		respondErr(c, "参数不完整")
		return
	}
	_, err := rt.FileSvc.RenameFile(filePath, newName)
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	respondOK(c, "文件已重命名为 «"+newName+"»")
}
