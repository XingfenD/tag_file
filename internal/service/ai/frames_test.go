package ai_test

// Adapter tests only: the extractor's own behaviour (probing, interval
// adaptation, scene cuts, thinning) is pinned in pkg/videoframe. What is left
// here is the service layer's contract — Chinese error wording and the
// ExtractedFrames ownership hand-off.

import (
	"bytes"
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/XingfenD/tag_file/internal/service/ai"
)

// TestFFmpegExtractor_CallerDeadlineIsNotBlamedOnInternalTimeout pins the error
// attribution of a run cut short by the *caller's* deadline: the user who
// cancelled a task must not be told the internal 120 s ceiling was hit.
func TestFFmpegExtractor_CallerDeadlineIsNotBlamedOnInternalTimeout(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("no ffmpeg")
	}

	videoPath := filepath.Join(t.TempDir(), "ramp.mp4")
	writeRampClip(t, videoPath)

	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()

	_, err := ai.NewFFmpegExtractor().Extract(ctx, videoPath, 1, 5)
	if err == nil {
		t.Fatal("Extract with a 1 ms deadline returned no error, want the run cut short")
	}
	if !strings.Contains(err.Error(), "调用方设定的时限") {
		t.Errorf("error %q, want it to report the deadline the caller set", err)
	}
	// 2m0s is how the internal extractTimeout renders: seeing it here would mean
	// the run was blamed on the ceiling it never reached.
	if strings.Contains(err.Error(), "2m0s") {
		t.Errorf("error %q blames the internal 2m0s extraction timeout", err)
	}
}

func TestFFmpegExtractor_MissingVideo(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("no ffmpeg")
	}

	extracted, err := ai.NewFFmpegExtractor().Extract(context.Background(), filepath.Join(t.TempDir(), "missing.mp4"), 1, 5)
	if err == nil {
		t.Fatalf("extract from a missing video returned %d frames and no error", len(extracted.Paths))
	}
	if extracted != nil {
		t.Errorf("extracted = %v, want nil next to an error", extracted)
	}
}

// writeRampClip generates a six-second brightness ramp; the deadline test only
// needs a clip ffmpeg can start decoding.
func writeRampClip(t *testing.T, path string) {
	t.Helper()
	cmd := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi",
		"-i", "nullsrc=s=128x96:d=6:r=10,geq=lum='trunc(255*T/6)':cb=128:cr=128",
		"-pix_fmt", "yuv420p", "-c:v", "mpeg4", path)
	var stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stderr, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("generate test clip: %v, ffmpeg 报错: %s", err, strings.TrimSpace(stderr.String()))
	}
}

// compile-time check: the adapter still hands out the pipeline's interface.
var _ ai.FrameExtractor = ai.NewFFmpegExtractor()
