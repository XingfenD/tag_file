package videoframe

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/XingfenD/tag_file/pkg/imghash"
)

// ffmpeg writes one JPEG per sampled frame into the scratch directory under
// this name pattern; the sequence number keeps the file names in frame order.
const (
	framePrefix  = "frame_"
	frameSuffix  = ".jpg"
	framePattern = framePrefix + "%04d" + frameSuffix
)

// Extract 返回覆盖全视频的候选帧路径（时间序；scratch 目录移交调用方 Cleanup）。
// 两遍 ffmpeg：第一遍只解码不落盘，select 按“探测时长拉宽的间隔 + 场景切换层”选候选，
// showinfo 打印时间戳；第二遍按幸存时间戳 fast-seek 各写一张 JPEG。候选预算刻意宽松。
func (e *FFmpegExtractor) Extract(ctx context.Context, videoPath string, opts ExtractOptions) (extracted *ExtractedFrames, err error) {
	opts = opts.withDefaults()

	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return nil, ErrFFmpegNotFound
	}

	duration := probeDuration(ctx, videoPath, opts)

	// The caller's own context, kept apart from the timeout one derived below:
	// a shorter caller deadline also surfaces as DeadlineExceeded on the
	// derived context, and that run must not be blamed on the internal limit.
	callerCtx := ctx
	limit := extractTimeout(duration, DefaultTimeoutFloor, DefaultTimeoutCap)
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()

	times, err := candidateTimes(ctx, videoPath, adaptiveInterval(opts.IntervalSeconds, duration, opts.MaxFrames, DefaultCandidateMultiplier), opts)
	if err != nil {
		return nil, extractCause(callerCtx, ctx, limit, err)
	}

	// Spend the candidate budget over the whole video: when the scan produced
	// more candidates, ThinUniform keeps the first and the last and samples the
	// rest evenly, so thinning never drops coverage at either end.
	if budget := opts.MaxFrames * DefaultCandidateMultiplier; len(times) > budget {
		idx := imghash.ThinUniform(len(times), budget)
		thinned := make([]float64, len(idx))
		for i, j := range idx {
			thinned[i] = times[j]
		}
		times = thinned
	}

	tmpDir, err := os.MkdirTemp("", opts.TempDirPrefix)
	if err != nil {
		return nil, &StageError{Stage: StageTemp, Err: err}
	}
	// The frames live in this directory and nowhere else: on an error they are
	// worthless and it goes with them; on success ExtractedFrames.Cleanup
	// removes it. The named return is what lets this defer tell the two apart.
	defer func() {
		if err != nil {
			os.RemoveAll(tmpDir)
		}
	}()

	paths := make([]string, 0, len(times))
	for i, ts := range times {
		// -ss before -i is a fast seek: ffmpeg jumps along the container index
		// and decodes from the nearest keyframe — cheap enough to run once per
		// candidate however many there are.
		outPath := filepath.Join(tmpDir, fmt.Sprintf(framePattern, i))
		var stderr bytes.Buffer
		cmd := exec.CommandContext(ctx, "ffmpeg",
			"-hide_banner", "-loglevel", "error", "-y",
			"-ss", strconv.FormatFloat(ts, 'f', -1, 64),
			"-i", videoPath,
			"-frames:v", "1",
			"-vf", fmt.Sprintf("scale='min(%d,iw)':-2", DefaultMaxWidth),
			"-q:v", "2",
			outPath,
		)
		cmd.Stderr = &stderr
		if runErr := cmd.Run(); runErr != nil {
			return nil, extractCause(callerCtx, ctx, limit, &StageError{
				Stage:     StageExtract,
				Frame:     i + 1,
				Timestamp: ts,
				Err:       runErr,
				Stderr:    strings.TrimSpace(stderr.String()),
			})
		}
		// Exit 0 with no usable file means the seek ran off the end of the
		// stream or the encoder produced nothing; stat is the check.
		info, statErr := os.Stat(outPath)
		if statErr != nil {
			return nil, &StageError{
				Stage:     StageInspect,
				Frame:     i + 1,
				Timestamp: ts,
				Err:       statErr,
				Stderr:    strings.TrimSpace(stderr.String()),
			}
		}
		if info.Size() == 0 {
			return nil, &StageError{
				Stage:     StageInspect,
				Frame:     i + 1,
				Timestamp: ts,
				Err:       ErrEmptyFrame,
				Stderr:    strings.TrimSpace(stderr.String()),
			}
		}
		paths = append(paths, outPath)
	}

	return &ExtractedFrames{Paths: paths, dir: tmpDir}, nil
}

// extractCause 先归因真实中止、再归罪 ffmpeg：derived ctx 同样报父级 DeadlineExceeded，
// 调用方期限必须排在前头免得被误报成内部限制；killed 的 info 日志多是进度噪音，期限与
// 取消分支不附 stderr。其余失败本就是 StageError。
func extractCause(callerCtx, ctx context.Context, limit time.Duration, err error) error {
	if callerErr := callerCtx.Err(); errors.Is(callerErr, context.DeadlineExceeded) {
		return fmt.Errorf("videoframe: caller deadline: %w", callerErr)
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return &TimeoutError{Limit: limit, Err: ctx.Err()}
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		// Cancellation, not a timeout: the wrap keeps errors.Is seeing
		// context.Canceled, which lets the caller tell a cancelled task
		// apart from a broken video.
		return fmt.Errorf("videoframe: extraction canceled: %w", ctxErr)
	}
	return err
}

// candidateTimes 跑第一遍（全解码不写帧），返回 select 选中的时间戳（时间序）。表达式
// 三层：isnan 强制首帧、gte(t-prev_selected_t,interval) 周期层（兜慢淡入与长镜头）、
// gt(scene,threshold) 补间隔内的硬切。select='…',showinfo 保持单参数且内层单引号原样——
// 那是 ffmpeg 的表达式转义，防 select() 内逗号被当滤镜链分隔。
func candidateTimes(ctx context.Context, videoPath string, interval float64, opts ExtractOptions) ([]float64, error) {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "ffmpeg",
		"-hide_banner", "-loglevel", "info",
		"-i", videoPath,
		"-an", "-sn", "-dn",
		"-vf", fmt.Sprintf("select='isnan(prev_selected_t)+gte(t-prev_selected_t,%s)+gt(scene,%s)',showinfo",
			strconv.FormatFloat(interval, 'f', -1, 64),
			strconv.FormatFloat(DefaultSceneCutThreshold, 'f', -1, 64)),
		"-f", "null", "-",
	)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, &StageError{Stage: StageScan, Err: err, Stderr: strings.TrimSpace(stderr.String())}
	}

	times := parseCandidateTimes(stderr.Bytes())
	if len(times) == 0 {
		// Exit code 0 with no selected frame happens on a video without a
		// video stream, so stderr is merged in to tell the two apart.
		return nil, &StageError{Stage: StageScan, Err: ErrNoFrames, Stderr: strings.TrimSpace(stderr.String())}
	}
	return times, nil
}
