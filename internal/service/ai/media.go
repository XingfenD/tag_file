package ai

import "github.com/XingfenD/tag_file/pkg/mediamime"

func IsMediaFile(name string) (kind string, ok bool) {
	kind, ok = mediamime.KindByExtension(name)
	if kind != mediamime.KindImage && kind != mediamime.KindVideo {
		return "", false
	}
	return kind, true
}

func MediaExts() (images, videos []string) {
	return mediamime.ExtsByKind(mediamime.KindImage), mediamime.ExtsByKind(mediamime.KindVideo)
}
