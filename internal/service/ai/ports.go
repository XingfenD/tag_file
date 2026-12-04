package ai

import (
	"context"
	"os"
)

// ExtractedFrames 是 FrameExtractor 的返回：时间序的已编码帧文件路径（不是内存字节）
// 与创建它的临时目录 dir。高帧率长视频的解码帧放不下内存，只有过滤最终选中的帧才被读回。
type ExtractedFrames struct {
	Paths []string
	dir   string
}

// Cleanup removes the scratch directory the frames live in. It is nil-safe and
// idempotent: calling it on a nil result, or twice, does nothing, so a caller
// can defer it unconditionally and the error paths (which return nil) stay
// leak-free. Test fakes leave dir empty and Cleanup becomes a no-op.
func (f *ExtractedFrames) Cleanup() {
	if f == nil || f.dir == "" {
		return
	}
	os.RemoveAll(f.dir)
	f.dir = ""
}

// FrameExtractor pulls frames out of a video file and returns them as encoded
// image files ordered by time. On success the caller owns the scratch
// directory inside the result and must call Cleanup; on error the return is
// nil and nothing was left behind.
type FrameExtractor interface {
	Extract(ctx context.Context, videoPath string, intervalSeconds float64, maxFrames int) (*ExtractedFrames, error)
}

// VisionClient sends a prompt plus images to a vision model and returns the raw
// text answer, unparsed.
type VisionClient interface {
	Recognize(ctx context.Context, prompt string, images [][]byte) (string, error)
}
