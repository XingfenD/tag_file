package mediamime_test

import (
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/pkg/mediamime"
)

// 媒体扩展必须解析成 MIME 型（video/… audio/…），不能退化为字面扩展名——
// 媒体分类与可播映射都只认 MIME 前缀。兜底表先行，断言前缀即可覆盖表中
// 与表外扩展：两者给出的大类必须一致。
func TestTypeByExtensionResolvesMediaTypes(t *testing.T) {
	cases := []struct{ path, wantPrefix string }{
		{"dir/clip.MP4", "video/"},
		{"clip.mp4", "video/"},
		{"clip.m4v", "video/"},
		{"clip.mov", "video/"},
		{"clip.webm", "video/"},
		{"clip.mkv", "video/"},
		{"clip.avi", "video/"},
		{"clip.ogv", "video/"},
		{"song.mp3", "audio/"},
		{"song.m4a", "audio/"},
		{"song.aac", "audio/"},
		{"song.flac", "audio/"},
		{"song.opus", "audio/"},
		{"song.ogg", "audio/"},
		{"voice.wav", "audio/"},
		{"pic.png", "image/"},
		{"pic.jpg", "image/"},
	}
	for _, c := range cases {
		if got := mediamime.TypeByExtension(c.path); !strings.HasPrefix(got, c.wantPrefix) {
			t.Errorf("TypeByExtension(%q) = %q, want prefix %q", c.path, got, c.wantPrefix)
		}
	}
}

// 表外类型维持既有约定：识别不了就存小写扩展名（.zzqq 选在任何环境表里都没有的名字）。
func TestTypeByExtensionUnknownFallsBackToExtension(t *testing.T) {
	if got := mediamime.TypeByExtension("report.ZZQQ"); got != ".zzqq" {
		t.Errorf("TypeByExtension(unknown ext) = %q, want %q", got, ".zzqq")
	}
}

func TestIsPlayableVideo(t *testing.T) {
	cases := []struct {
		mime string
		want bool
	}{
		{"video/mp4", true},
		{"video/webm", true},
		{"video/ogg", true},
		{"video/quicktime", true},
		{"video/x-matroska", false},
		{"image/jpeg", false},
		{"", false},
	}
	for _, c := range cases {
		if got := mediamime.IsPlayableVideo(c.mime); got != c.want {
			t.Errorf("IsPlayableVideo(%q) = %v, want %v", c.mime, got, c.want)
		}
	}
}

func TestMediaKind(t *testing.T) {
	cases := []struct{ mime, want string }{
		{"image/png", "image"},
		{"image/jpeg; charset=binary", "image"},
		{"video/mp4", "video"},
		{"video/x-matroska", "video"},
		{"audio/mpeg", "audio"},
		{"application/pdf", ""},
		{".zzqq", ""},
		{"", ""},
		{"videos", ""},
	}
	for _, c := range cases {
		if got := mediamime.MediaKind(c.mime); got != c.want {
			t.Errorf("MediaKind(%q) = %q, want %q", c.mime, got, c.want)
		}
	}
}
