// Package mediamime 判定文件扩展名对应的内容类型，并把 MIME 串归类为
// image / video / audio。Go 内置 MIME 表缺这些常见媒体扩展，而
// /etc/mime.types 在 musl 容器里根本不存在、在 macOS 上也未必覆盖——
// 一旦落空、类型按字面扩展入库（".mp4"），按「video/」前缀的媒体分类与
// video/mp4 可播映射就会失配。内建兜底表优先，环境 MIME 表作为补充。
package mediamime

import (
	"mime"
	"path/filepath"
	"strings"
)

var fallback = map[string]string{
	".mp4":  "video/mp4",
	".m4v":  "video/mp4",
	".mov":  "video/quicktime",
	".webm": "video/webm",
	".mkv":  "video/x-matroska",
	".avi":  "video/x-msvideo",
	".ogv":  "video/ogg",
	".mp3":  "audio/mpeg",
	".m4a":  "audio/mp4",
	".aac":  "audio/aac",
	".wav":  "audio/wav",
	".flac": "audio/flac",
	".opus": "audio/opus",
	".ogg":  "audio/ogg",
}

// TypeByExtension 按「媒体兜底表 → 系统/Go 内置 MIME 表 → 小写扩展名」
// 的顺序返回 path 扩展名对应的内容类型。兜底表优先，避免环境表把 .webm
// 这类双用途扩展归到错误的大类（Go 1.25 起 TypeByExtension(".webm") 是 audio/webm）。
func TypeByExtension(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	if t, ok := fallback[ext]; ok {
		return t
	}
	if t := mime.TypeByExtension(ext); t != "" {
		return t
	}
	return ext
}

var playableVideos = map[string]bool{
	"video/mp4":       true,
	"video/webm":      true,
	"video/ogg":       true,
	"video/quicktime": true,
}

// IsPlayableVideo reports whether a browser can play the video MIME type inline.
func IsPlayableVideo(mimeType string) bool {
	return playableVideos[mimeType]
}

// MediaKind 把内容类型串归为 "image" / "video" / "audio"，其余返回 ""。
func MediaKind(mimeType string) string {
	for _, kind := range [...]string{"image", "video", "audio"} {
		if strings.HasPrefix(mimeType, kind+"/") {
			return kind
		}
	}
	return ""
}
