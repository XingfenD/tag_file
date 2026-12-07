// Package mediamime maps media file extensions to MIME types and coarse kinds.
package mediamime

import (
	"mime"
	"path/filepath"
	"sort"
	"strings"
)

const (
	KindImage = "image"
	KindVideo = "video"
	KindAudio = "audio"
)

type mediaType struct {
	mime string
	kind string
}

var byExt = map[string]mediaType{
	".jpg":  {"image/jpeg", KindImage},
	".jpeg": {"image/jpeg", KindImage},
	".png":  {"image/png", KindImage},
	".webp": {"image/webp", KindImage},
	".mp4":  {"video/mp4", KindVideo},
	".m4v":  {"video/mp4", KindVideo},
	".mov":  {"video/quicktime", KindVideo},
	".webm": {"video/webm", KindVideo},
	".mkv":  {"video/x-matroska", KindVideo},
	".avi":  {"video/x-msvideo", KindVideo},
	".ogv":  {"video/ogg", KindVideo},
	".mp3":  {"audio/mpeg", KindAudio},
	".m4a":  {"audio/mp4", KindAudio},
	".aac":  {"audio/aac", KindAudio},
	".wav":  {"audio/wav", KindAudio},
	".flac": {"audio/flac", KindAudio},
	".opus": {"audio/opus", KindAudio},
	".ogg":  {"audio/ogg", KindAudio},
}

// TypeByExtension checks the table before the environment so system data
// cannot mis-file dual-use extensions (Go 1.25 maps .webm to audio/webm);
// unknown extensions fall back to the lowercased extension itself.
func TypeByExtension(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	if t, ok := byExt[ext]; ok {
		return t.mime
	}
	if t := mime.TypeByExtension(ext); t != "" {
		return t
	}
	return ext
}

// KindByExtension is table-only — no system MIME lookup — so the accepted
// set stays deterministic across environments.
func KindByExtension(path string) (string, bool) {
	t, ok := byExt[strings.ToLower(filepath.Ext(path))]
	if !ok {
		return "", false
	}
	return t.kind, true
}

func ExtsByKind(kind string) []string {
	out := make([]string, 0, len(byExt))
	for ext, t := range byExt {
		if t.kind == kind {
			out = append(out, strings.TrimPrefix(ext, "."))
		}
	}
	sort.Strings(out)
	return out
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
