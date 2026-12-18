package api

import (
	"context"
	"errors"
	"fmt"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/XingfenD/tag_file/internal/model"
	aiSvc "github.com/XingfenD/tag_file/internal/service/ai"
	fileSvc "github.com/XingfenD/tag_file/internal/service/file"
	"github.com/XingfenD/tag_file/pkg/mediamime"
	"github.com/gin-gonic/gin"
)

// FileItem is one file row returned by the file APIs.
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

type FileTagItem struct {
	ID       uint   `json:"id"`
	TagID    uint   `json:"tag_id"`
	TagName  string `json:"tag_name"`
	TagPath  string `json:"tag_path"`
	Value    string `json:"value"`
	Category string `json:"category"`
}

// fileItemOf is the single mapping from a stored file to its wire shape.
func fileItemOf(f model.File) FileItem {
	return FileItem{
		ID:      f.FileID,
		Path:    f.FilePath,
		Name:    f.FileName,
		Size:    f.FileSize,
		Type:    f.FileType,
		TagCnt:  f.TagCnt,
		TagDone: f.TagDone,
	}
}

// fileTagItemsOf maps stored associations to their wire rows; tagPath comes
// from the batch path lookup keyed by tag id.
func fileTagItemsOf(fileTags []model.TagGroupTag, paths map[uint]string) []FileTagItem {
	items := make([]FileTagItem, 0, len(fileTags))
	for _, ft := range fileTags {
		items = append(items, FileTagItem{
			ID:       ft.ID,
			TagID:    ft.Tag.TagID,
			TagName:  ft.Tag.TagName,
			TagPath:  paths[ft.Tag.TagID],
			Value:    ft.TagValue,
			Category: ft.Tag.Category.CategoryName,
		})
	}
	return items
}

func groupItemsOf(groupsWithCounts []fileSvc.GroupWithCount) []GroupItem {
	items := make([]GroupItem, 0, len(groupsWithCounts))
	for _, gc := range groupsWithCounts {
		items = append(items, GroupItem{
			ID:        gc.Group.GroupID,
			Name:      gc.Group.GroupName,
			IsDefault: gc.Group.IsDefault,
			TagCount:  gc.TagCount,
		})
	}
	return items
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
	Pagination         Pagination         `json:"pagination"`
}

// maxRandomExclude bounds the already-shown id list a client may send.
const maxRandomExclude = 500

// wildcardPathParam strips the leading "/" that gin wildcard params include
// and URL-unescapes the relative file path for DB lookup.
func wildcardPathParam(c *gin.Context) string {
	raw := strings.TrimPrefix(c.Param("path"), "/")
	if filePath, err := url.PathUnescape(raw); err == nil {
		return filePath
	}
	return raw
}

// HandleFileRandom 抽一个待打标文件（?scope=&exclude=），跳过已给过的 id。
func (rt *Router) HandleFileRandom(c *gin.Context) {
	pick, err := rt.FileSvc.RandomFile(c.Query("scope"), parseIDs(strings.Split(c.Query("exclude"), ","), maxRandomExclude))
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	if pick == nil {
		respondOK(c, "没有可推荐的文件", map[string]any{"file": nil, "max_exclude": maxRandomExclude})
		return
	}

	f := pick.File
	respondOK(c, "ok", map[string]any{
		"file":        fileItemOf(*f),
		"pool_total":  pick.Total,
		"remaining":   pick.Remaining,
		"exhausted":   pick.Exhausted,
		"max_exclude": maxRandomExclude,
	})
}

// HandleFileDetail returns the detail row with its groups and tags.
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

	groupsWithCounts, err := rt.FileSvc.ListGroupsWithCounts(filePath)
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	selectedGroupID, ok := optionalUintQuery(c, "group_id", "无效的标签组ID")
	if !ok {
		return
	}
	if selectedGroupID == 0 && len(groupsWithCounts) > 0 {
		selectedGroupID = groupsWithCounts[0].Group.GroupID
	}

	page := parsePage(c)

	// File tags for selected group; without a group the page is empty but the
	// pagination envelope stays in the response.
	var fileTags []model.TagGroupTag
	var pg Pagination
	if selectedGroupID > 0 {
		fileTags, pg, err = loadPaged(page, defaultPageSize, func(offset, limit int) ([]model.TagGroupTag, int64, error) {
			return rt.FileSvc.ListFileTagsByGroup(filePath, selectedGroupID, offset, limit)
		})
		if err != nil {
			respondServiceErr(c, err)
			return
		}
	} else {
		pg = computePagination(0, page, defaultPageSize)
	}

	fileTagIDs := make([]uint, 0, len(fileTags))
	for _, ft := range fileTags {
		fileTagIDs = append(fileTagIDs, ft.Tag.TagID)
	}
	paths, err := rt.TagSvc.TagPathsByIDs(fileTagIDs)
	if err != nil {
		respondServiceErr(c, err)
		return
	}

	tagItems := fileTagItemsOf(fileTags, paths)
	groupItems := groupItemsOf(groupsWithCounts)

	mediaType := mediamime.MediaKind(file.FileType)
	videoPlayable := mediamime.IsPlayableVideo(file.FileType)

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

	fileItem := fileItemOf(*file)
	fileItem.AIStatus = aiStatus[file.FileID]
	detail := FileDetailData{
		File:               fileItem,
		MediaType:          mediaType,
		VideoPlayable:      videoPlayable,
		Groups:             groupItems,
		Tags:               tagItems,
		PendingSuggestions: pendingItems,
		Pagination:         pg,
	}

	respondOK(c, "ok", map[string]any{"detail": detail})
}

const strictContentSecurityPolicy = "default-src 'none'; style-src 'unsafe-inline'"

func isActiveRawMediaType(mediaType string) bool {
	switch mediaType {
	case "text/html", "text/xml", "application/xml":
		return true
	}
	return strings.HasSuffix(mediaType, "+xml")
}

func parseMediaType(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if mediaType, _, err := mime.ParseMediaType(raw); err == nil {
		return mediaType
	}
	if i := strings.IndexByte(raw, ';'); i >= 0 {
		raw = raw[:i]
	}
	return strings.ToLower(strings.TrimSpace(raw))
}

// Raw previews are re-read from disk, so cache briefly; thumbnails carry an
// ETag and versioned paths, so they can be cached for a day.
const (
	rawPreviewMaxAgeSeconds = 60
	thumbMaxAgeSeconds      = 86400
)

// rawNeedsStrictCSP reports whether a raw file may be served as an active
// document. Unknown extensions count because ServeContent sniffs their bytes
// and can emit text/html.
func rawNeedsStrictCSP(f *model.File) bool {
	if isActiveRawMediaType(parseMediaType(f.FileType)) {
		return true
	}
	extensionType := parseMediaType(mime.TypeByExtension(strings.ToLower(filepath.Ext(f.FilePath))))
	if extensionType == "" {
		return true
	}
	return isActiveRawMediaType(extensionType)
}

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
	c.Header("Cache-Control", fmt.Sprintf("private, max-age=%d", rawPreviewMaxAgeSeconds))
	c.Header("X-Content-Type-Options", "nosniff")
	if rawNeedsStrictCSP(f) {
		c.Header("Content-Security-Policy", strictContentSecurityPolicy)
	}
	c.File(rt.FileSvc.ResolveAbsPath(f.FilePath))
}

func (rt *Router) HandleFileThumb(c *gin.Context) {
	id, ok := parseUintParam(c, "id", "无效的文件ID")
	if !ok {
		return
	}
	size, ok := optionalUintQuery(c, "s", "无效的缩略图尺寸")
	if !ok {
		return
	}

	thumb, err := rt.FileSvc.Thumbnail(c.Request.Context(), id, int(size))
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return
		}
		respondServiceErr(c, err)
		return
	}

	f, err := os.Open(thumb.Path)
	if err != nil {
		respondServiceErr(c, err)
		return
	}
	defer f.Close()

	c.Header("Cache-Control", fmt.Sprintf("private, max-age=%d", thumbMaxAgeSeconds))
	c.Header("ETag", thumb.ETag)
	c.Header("Content-Type", thumb.ContentType)
	c.Header("X-Content-Type-Options", "nosniff")
	if thumb.ContentType == "image/svg+xml" {
		c.Header("Content-Security-Policy", strictContentSecurityPolicy)
	}
	http.ServeContent(c.Writer, c.Request, filepath.Base(thumb.Path), thumb.ModTime, f)
}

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

// HandleImportFile accepts a multipart upload or a workspace-relative path string.
func (rt *Router) HandleImportFile(c *gin.Context) {
	upload, header, upErr := c.Request.FormFile("file")
	if upErr == nil {
		defer upload.Close()
		file, err := rt.FileSvc.ImportUploaded(header.Filename, upload)
		if err != nil {
			respondServiceErr(c, err)
			return
		}
		respondOK(c, "文件 «"+file.FileName+"» 已导入")
		return
	}

	/* 只有"没带文件字段"才回落到路径导入；multipart 损坏或中断是请求本身的
	   错误，回落会把坏掉的上传伪装成"没选文件"。 */
	if !errors.Is(upErr, http.ErrMissingFile) && !errors.Is(upErr, http.ErrNotMultipart) {
		log.Printf("[api] import: parse upload: %v", upErr)
		respondErr(c, "上传文件解析失败，请重新选择文件")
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
