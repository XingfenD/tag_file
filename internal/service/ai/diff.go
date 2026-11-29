package ai

import (
	"errors"
	"fmt"

	"github.com/XingfenD/tag_file/pkg/imghash"
)

// FilterSimilarFrames walks the frame files in time order and drops the ones
// that look like a frame it already kept: a scene held for ten seconds costs
// one frame, not ten model calls. The perceptual hash and the thinning live in
// pkg/imghash; this wrapper only turns their neutral errors into the Chinese
// text the task log and the review queue show.
//
// threshold and maxFrames come from Settings(), which already falls back to
// its defaults.
func FilterSimilarFrames(paths []string, threshold int, maxFrames int) ([][]byte, error) {
	kept, err := imghash.FilterSimilarFiles(paths, threshold, maxFrames)
	if err != nil {
		return nil, frameError(err)
	}
	return kept, nil
}

// frameError words a pkg/imghash failure the way the rest of the pipeline
// reports a frame problem, keeping the original error reachable through
// errors.Is/As.
func frameError(err error) error {
	var frameErr *imghash.FrameError
	if !errors.As(err, &frameErr) {
		return err
	}
	if frameErr.Op == "read" {
		return fmt.Errorf("读取帧文件 %s 失败: %w", frameErr.Path, frameErr.Err)
	}
	return fmt.Errorf("第 %d 帧解码失败: %w", frameErr.Index+1, frameErr.Err)
}
