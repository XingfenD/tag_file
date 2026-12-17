package ai

import (
	"context"

	"github.com/XingfenD/tag_file/pkg/videoframe"
)

// FrameExtractor returns encoded image files ordered by time; on success the
// caller owns the scratch directory in the result and must call Cleanup, while
// on error the return is nil with nothing left behind.
type FrameExtractor interface {
	Extract(ctx context.Context, videoPath string, intervalSeconds float64, maxFrames int) (*videoframe.ExtractedFrames, error)
}

// VisionClient sends a prompt plus images to a vision model and returns the
// raw text answer, unparsed.
type VisionClient interface {
	Complete(ctx context.Context, prompt string, images [][]byte) (string, error)
}
