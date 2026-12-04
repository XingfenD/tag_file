package ai

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/XingfenD/tag_file/pkg/videoframe"
)

// frameExtractor adapts pkg/videoframe to the pipeline's FrameExtractor seam.
// The extractor itself knows nothing about tag_file; this wrapper supplies the
// business defaults (scratch directory name, log prefix) and words its errors
// for the task log and the review queue.
type frameExtractor struct {
	inner videoframe.Extractor
}

var _ FrameExtractor = (*frameExtractor)(nil)

// NewFFmpegExtractor returns the frame extractor the recognition pipeline uses
// for video files. ffmpeg is an external dependency: when it is missing Extract
// says so instead of pretending the video had no frames.
func NewFFmpegExtractor() FrameExtractor {
	return &frameExtractor{inner: videoframe.NewFFmpegExtractor()}
}

// Extract pulls candidate frames out of one video and transfers ownership of
// the scratch directory to the returned ExtractedFrames.
func (e *frameExtractor) Extract(ctx context.Context, videoPath string, intervalSeconds float64, maxFrames int) (*ExtractedFrames, error) {
	// Kept apart from the context handed to the extractor: that one gains the
	// extractor's own deadline, and only the caller's error may be blamed on
	// the caller's limit.
	callerCtx := ctx

	extracted, err := e.inner.Extract(ctx, videoPath, videoframe.ExtractOptions{
		IntervalSeconds: intervalSeconds,
		MaxFrames:       maxFrames,
		TempDirPrefix:   "tagfile-ai-",
		Logf: func(format string, args ...any) {
			log.Printf("[ai] "+format, args...)
		},
	})
	if err != nil {
		return nil, wrapExtractError(callerCtx, err)
	}
	return &ExtractedFrames{Paths: extracted.Paths, dir: extracted.Dir()}, nil
}

// wrapExtractError maps pkg/videoframe's neutral failures to the Chinese
// wording the pipeline shows, keeping the original error reachable so
// errors.Is can still tell a deadline or a cancellation apart.
func wrapExtractError(callerCtx context.Context, err error) error {
	if callerErr := callerCtx.Err(); errors.Is(callerErr, context.DeadlineExceeded) {
		return ffmpegError("ffmpeg 抽帧超过调用方设定的时限已中止", callerErr, nil)
	}

	var timeoutErr *videoframe.TimeoutError
	if errors.As(err, &timeoutErr) {
		return ffmpegError(fmt.Sprintf("ffmpeg 抽帧超过 %s 已中止", timeoutErr.Limit), timeoutErr.Err, nil)
	}
	if errors.Is(err, context.Canceled) {
		return ffmpegError("ffmpeg 抽帧已取消", err, nil)
	}
	if errors.Is(err, videoframe.ErrFFmpegNotFound) {
		return errors.New("未找到 ffmpeg,请先安装")
	}

	var stageErr *videoframe.StageError
	if errors.As(err, &stageErr) {
		switch stageErr.Stage {
		case videoframe.StageTemp:
			return fmt.Errorf("创建临时目录失败: %w", stageErr.Err)
		case videoframe.StageScan:
			// Exit 0 with no selected frame is a video without a video stream;
			// stderr is quoted to tell that apart from a broken scan.
			if errors.Is(stageErr.Err, videoframe.ErrNoFrames) {
				return ffmpegError("未能从视频识别任何候选帧", nil, []byte(stageErr.Stderr))
			}
			return ffmpegError("ffmpeg 候选帧扫描失败", stageErr.Err, []byte(stageErr.Stderr))
		case videoframe.StageExtract:
			return ffmpegError(fmt.Sprintf("第 %d 帧(%.3fs)抽取失败", stageErr.Frame, stageErr.Timestamp), stageErr.Err, []byte(stageErr.Stderr))
		case videoframe.StageInspect:
			return ffmpegError(fmt.Sprintf("第 %d 帧(%.3fs)没有产出图像", stageErr.Frame, stageErr.Timestamp), stageErr.Err, []byte(stageErr.Stderr))
		}
	}
	return err
}

// ffmpegError builds the user-facing error of a failed run: the exit status (when
// there is one) first, then whatever ffmpeg complained about. -loglevel error
// means any stderr output is about this very run, so it belongs in the message
// instead of being dropped or logged.
func ffmpegError(action string, err error, stderr []byte) error {
	if err != nil {
		err = fmt.Errorf("%s: %w", action, err)
	} else {
		err = errors.New(action)
	}
	if text := strings.TrimSpace(string(stderr)); text != "" {
		return fmt.Errorf("%w, ffmpeg 报错: %s", err, text)
	}
	return err
}
