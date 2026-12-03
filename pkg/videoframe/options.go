// Package videoframe extracts still frames from a video by shelling out to
// ffmpeg: a first pass scans the whole timeline for periodic and scene-change
// candidates, and a second pass fast-seeks each candidate and writes one JPEG.
// It knows nothing about what the frames are used for.
package videoframe

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"
)

// Defaults chosen for the common case: one frame per second, a ten-frame
// budget, and a 768 px width cap. Callers may override every one of them
// through ExtractOptions.
const (
	DefaultIntervalSeconds     = 1.0
	DefaultSceneCutThreshold   = 0.3
	DefaultMaxFrames           = 10
	DefaultMaxWidth            = 768
	DefaultCandidateMultiplier = 10
	DefaultTempDirPrefix       = "videoframe-"

	DefaultTimeoutFloor = 120 * time.Second
	DefaultTimeoutCap   = 30 * time.Minute
	DefaultProbeTimeout = 10 * time.Second
)

// Errors callers can match with errors.Is. StageError wraps the underlying
// command or filesystem error, so errors.As still reaches it.
var (
	ErrFFmpegNotFound = errors.New("videoframe: ffmpeg executable not found in PATH")
	ErrNoFrames       = errors.New("videoframe: no frames selected from the video")
	ErrEmptyFrame     = errors.New("videoframe: frame file is empty")
)

// StageError reports which step of an extraction failed. Stage is one of the
// Stage* constants, Frame is 1-based for single-frame steps and 0 otherwise,
// and Stderr holds whatever ffmpeg printed for the run (already trimmed).
type StageError struct {
	Stage     string
	Frame     int
	Timestamp float64
	Err       error
	Stderr    string
}

const (
	// StageScan is the first full-decode pass that selects candidate times.
	StageScan = "scan"
	// StageExtract is one fast-seek run that writes a single frame.
	StageExtract = "extract"
	// StageInspect checks the file a successful seek produced.
	StageInspect = "inspect"
	// StageTemp is the creation of the scratch directory.
	StageTemp = "temp"
)

func (e *StageError) Error() string {
	switch e.Stage {
	case StageExtract, StageInspect:
		return fmt.Sprintf("videoframe: %s frame %d at %.3fs: %v", e.Stage, e.Frame, e.Timestamp, e.Err)
	default:
		return fmt.Sprintf("videoframe: %s: %v", e.Stage, e.Err)
	}
}

func (e *StageError) Unwrap() error { return e.Err }

// TimeoutError reports that the extractor's own wall-clock ceiling ended the
// run. A caller deadline is reported as a plain context.DeadlineExceeded wrap
// instead, so callers can tell the two limits apart.
type TimeoutError struct {
	Limit time.Duration
	Err   error
}

func (e *TimeoutError) Error() string {
	return fmt.Sprintf("videoframe: extraction exceeded %s", e.Limit)
}

func (e *TimeoutError) Unwrap() error { return e.Err }

// ExtractOptions configures one extraction. Zero values take the package
// defaults, so the common call site only sets what it cares about.
type ExtractOptions struct {
	// IntervalSeconds is the periodic sampling interval before adaptation.
	IntervalSeconds float64
	// SceneCutThreshold is the ffmpeg scene score that counts as a hard cut.
	SceneCutThreshold float64
	// MaxFrames is the number of distinct frames the caller ultimately wants;
	// the candidate budget is MaxFrames * CandidateMultiplier.
	MaxFrames int
	// MaxWidth caps the width of each written JPEG; height keeps its ratio.
	MaxWidth int
	// CandidateMultiplier scales MaxFrames into the scan budget.
	CandidateMultiplier int
	// TimeoutFloor and TimeoutCap clamp the per-run ffmpeg ceiling, which is
	// derived from the probed duration.
	TimeoutFloor time.Duration
	TimeoutCap   time.Duration
	// ProbeTimeout bounds the ffprobe duration lookup on its own.
	ProbeTimeout time.Duration
	// TempDirPrefix names the scratch directory created for the frames.
	TempDirPrefix string
	// Logf receives progress and fallback notices. nil disables logging.
	Logf func(string, ...any)
}

// withDefaults fills every zero field. It is a value receiver so callers keep
// the options they passed.
func (o ExtractOptions) withDefaults() ExtractOptions {
	if o.IntervalSeconds <= 0 {
		o.IntervalSeconds = DefaultIntervalSeconds
	}
	if o.SceneCutThreshold <= 0 {
		o.SceneCutThreshold = DefaultSceneCutThreshold
	}
	if o.MaxFrames <= 0 {
		o.MaxFrames = DefaultMaxFrames
	}
	if o.MaxWidth <= 0 {
		o.MaxWidth = DefaultMaxWidth
	}
	if o.CandidateMultiplier <= 0 {
		o.CandidateMultiplier = DefaultCandidateMultiplier
	}
	if o.TimeoutFloor <= 0 {
		o.TimeoutFloor = DefaultTimeoutFloor
	}
	if o.TimeoutCap <= 0 {
		o.TimeoutCap = DefaultTimeoutCap
	}
	// A cap below the floor would let a long video run shorter than a short
	// one; the floor wins so the ceiling never contradicts it.
	if o.TimeoutCap < o.TimeoutFloor {
		o.TimeoutCap = o.TimeoutFloor
	}
	if o.ProbeTimeout <= 0 {
		o.ProbeTimeout = DefaultProbeTimeout
	}
	if o.TempDirPrefix == "" {
		o.TempDirPrefix = DefaultTempDirPrefix
	}
	return o
}

// ExtractedFrames is what Extract hands back: encoded JPEG files in time
// order, inside a scratch directory the caller now owns.
type ExtractedFrames struct {
	Paths []string

	dir string
}

// Dir is the scratch directory holding Paths. It stays unexported on the
// struct so only Cleanup removes it; this accessor exists for adapters that
// need to transfer ownership to their own result type.
func (e *ExtractedFrames) Dir() string {
	if e == nil {
		return ""
	}
	return e.dir
}

// Cleanup removes the scratch directory. It is nil-safe and idempotent.
func (e *ExtractedFrames) Cleanup() {
	if e == nil || e.dir == "" {
		return
	}
	os.RemoveAll(e.dir)
	e.dir = ""
}

// Extractor pulls frames out of a video file.
type Extractor interface {
	Extract(ctx context.Context, videoPath string, opts ExtractOptions) (*ExtractedFrames, error)
}

// FFmpegExtractor implements Extractor with the ffmpeg and ffprobe binaries
// found in PATH. It holds no state, so one value serves every call.
type FFmpegExtractor struct{}

// NewFFmpegExtractor returns the default extractor.
func NewFFmpegExtractor() Extractor {
	return &FFmpegExtractor{}
}
