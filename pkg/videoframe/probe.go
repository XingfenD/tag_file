package videoframe

import (
	"context"
	"math"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// candidateTimePattern matches the timestamp showinfo prints per selected
// frame ("pts_time:2.5", also plain "pts_time:0"). Integers and decimals
// only; showinfo never prints a negative or hex timestamp.
var candidateTimePattern = regexp.MustCompile(`pts_time:([0-9]+(?:\.[0-9]+)?)`)

// probeDuration asks ffprobe how long the video is, in seconds. Every failure
// — ffprobe missing, non-zero exit, unparsable or non-positive output, the
// context ending first — logs and returns 0, which callers read as "stay on
// the configured interval": probing is an optimisation, never a reason for
// Extract to fail.
func probeDuration(ctx context.Context, videoPath string, opts ExtractOptions) float64 {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		logf(opts, "ffprobe not found, keeping the configured interval: %v", err)
		return 0
	}

	ctx, cancel := context.WithTimeout(ctx, DefaultProbeTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "ffprobe",
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1",
		videoPath,
	)
	out, err := cmd.Output()
	if err != nil {
		logf(opts, "probing %s duration failed, keeping the configured interval: %v", videoPath, err)
		return 0
	}
	duration, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	// NaN slips past "duration <= 0" and Inf turns every later byte count into
	// an overflow: both must be rejected here, not converted downstream.
	if err != nil || math.IsNaN(duration) || math.IsInf(duration, 0) || duration <= 0 {
		logf(opts, "ffprobe reported unusable duration %q for %s, keeping the configured interval", strings.TrimSpace(string(out)), videoPath)
		return 0
	}
	return duration
}

// adaptiveInterval stretches the configured sampling interval so that a video
// whose duration is known yields about maxFrames*multiplier periodic candidates
// spread over its whole runtime instead of clustering at the start. Without a
// duration (ffprobe missing or broken) it is the configured interval, and the
// candidate thinning in Extract takes over the coverage job.
func adaptiveInterval(configInterval, duration float64, maxFrames, multiplier int) float64 {
	if duration <= 0 {
		return configInterval
	}
	if stretched := duration / float64(maxFrames*multiplier); stretched > configInterval {
		return stretched
	}
	return configInterval
}

// extractTimeout is the wall-clock ceiling for one extraction of a video this
// long. Two times the duration covers the first pass (a full decode) plus the
// second pass (one fast seek per candidate) even on a busy machine, clamped
// into [floor, cap]; duration 0 — everything ffprobe could not answer — takes
// the floor.
func extractTimeout(duration float64, floor, cap time.Duration) time.Duration {
	if math.IsNaN(duration) || duration <= 0 {
		return floor
	}
	// Compare in float before converting: a huge duration overflows int64 into a
	// negative Duration that would silently fall back to the floor instead of
	// the cap.
	nanos := 2 * duration * float64(time.Second)
	if math.IsInf(nanos, 0) || nanos >= float64(cap) {
		return cap
	}
	timeout := time.Duration(nanos)
	if timeout < floor {
		return floor
	}
	return timeout
}

// parseCandidateTimes extracts the pts_time of every frame showinfo printed,
// in the order they appear, which is ffmpeg's frame order. Lines without a
// timestamp (the banner, stream maps) are noise the regexp simply skips.
func parseCandidateTimes(showinfo []byte) []float64 {
	times := make([]float64, 0, len(showinfo)/64+1)
	for _, match := range candidateTimePattern.FindAllSubmatch(showinfo, -1) {
		// The regexp already guarantees a parsable decimal; skipping an odd
		// line is safer than aborting over it.
		ts, err := strconv.ParseFloat(string(match[1]), 64)
		if err != nil {
			continue
		}
		times = append(times, ts)
	}
	return times
}

// logf sends one notice to the injected logger, if any.
func logf(opts ExtractOptions, format string, args ...any) {
	if opts.Logf != nil {
		opts.Logf(format, args...)
	}
}
