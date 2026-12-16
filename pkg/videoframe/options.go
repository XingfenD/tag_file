// Package videoframe extracts still frames from a video by shelling out to
// ffmpeg in two passes: scan timeline candidates, then fast-seek and write JPEGs.
package videoframe

import (
	"errors"
	"fmt"
	"os"
	"time"
)

// Defaults: one frame per second, ten-frame budget, 768 px width cap; interval,
// frame budget and scratch prefix are overridable through ExtractOptions.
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

// ExtractOptions configures one extraction; zero values take package defaults.
// Scene threshold, width cap, candidate multiplier and timeout bounds are fixed.
type ExtractOptions struct {
	// IntervalSeconds is the periodic sampling interval before adaptation.
	IntervalSeconds float64
	// MaxFrames is the number of distinct frames the caller ultimately wants;
	// the candidate budget is MaxFrames * DefaultCandidateMultiplier.
	MaxFrames int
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
	if o.MaxFrames <= 0 {
		o.MaxFrames = DefaultMaxFrames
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

// NewExtractedFrames wraps existing file paths with an owning scratch dir for
// fakes and adapters; dir stays unexported so only Cleanup removes it.
func NewExtractedFrames(paths []string, dir string) *ExtractedFrames {
	return &ExtractedFrames{Paths: paths, dir: dir}
}

// Cleanup removes the scratch directory. It is nil-safe and idempotent.
func (e *ExtractedFrames) Cleanup() {
	if e == nil || e.dir == "" {
		return
	}
	os.RemoveAll(e.dir)
	e.dir = ""
}
