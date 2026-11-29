package ai_test

import (
	"os"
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
