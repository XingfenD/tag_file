// Package mediamime 判定文件扩展名对应的内容类型，并把 MIME 串归类为
// image / video / audio。Go 内置 MIME 表缺这些常见媒体扩展，而
// /etc/mime.types 在 musl 容器里根本不存在、在 macOS 上也未必覆盖——
// 一旦落空、类型按字面扩展入库（".mp4"），按「video/」前缀的媒体分类与
// video/mp4 可播映射就双双失配。这张兜底表让环境 MIME 表只做补充、不做裁决。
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

// TypeByExtension 按「系统/Go 内置 MIME 表 → 媒体兜底表 → 小写扩展名」
// 的顺序返回 path 扩展名对应的内容类型。
func TypeByExtension(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	if t := mime.TypeByExtension(ext); t != "" {
		return t
	}
	if t, ok := fallback[ext]; ok {
		return t
	}
	return ext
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
