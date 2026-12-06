package ai

import (
	"context"

	"github.com/XingfenD/tag_file/pkg/videoframe"
)

// FrameExtractor pulls frames out of a video file and returns them as encoded
// image files ordered by time. On success the caller owns the scratch
// directory inside the result and must call Cleanup; on error the return is
// nil and nothing was left behind.
type FrameExtractor interface {
	Extract(ctx context.Context, videoPath string, intervalSeconds float64, maxFrames int) (*videoframe.ExtractedFrames, error)
}

// VisionClient sends a prompt plus images to a vision model and returns the
// raw text answer, unparsed.
type VisionClient interface {
	Complete(ctx context.Context, prompt string, images [][]byte) (string, error)
}
