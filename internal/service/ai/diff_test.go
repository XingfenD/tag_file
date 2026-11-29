package ai_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/internal/service/ai"
)

// TestFilterSimilarFrames_WordsDecodeFailureInChinese pins the adapter's only
// job: pkg/imghash reports a neutral FrameError, the service layer names the
// frame in the language the task log uses.
func TestFilterSimilarFrames_WordsDecodeFailureInChinese(t *testing.T) {
	path := filepath.Join(t.TempDir(), "frame_0000.jpg")
	if err := os.WriteFile(path, []byte("not an image"), 0o644); err != nil {
		t.Fatalf("write frame: %v", err)
	}

	got, err := ai.FilterSimilarFrames([]string{path}, 10, 10)
	if err == nil {
		t.Fatalf("undecodable frame kept %d frames with no error, want an error", len(got))
	}
	if got != nil {
		t.Errorf("frames = %d, want nil next to an error", len(got))
	}
	if !strings.Contains(err.Error(), "第 1 帧解码失败") {
		t.Errorf("error %q, want it to name 第 1 帧解码失败", err)
	}
}

func TestFFmpegExtractor_MissingBinaryOrZeroFrames(t *testing.T) {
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
