package ai_test

import (
	"errors"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/internal/service/ai"
)

// TestFilterSimilarFrames_WrapsDecodeFailure pins the adapter's only job:
// pkg/imghash reports a neutral FrameError, and the service layer rewords it
// around the 1-based frame index while keeping the decode cause reachable.
func TestFilterSimilarFrames_WrapsDecodeFailure(t *testing.T) {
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
	if !errors.Is(err, image.ErrFormat) {
		t.Errorf("error %q 未保留底层解码失败 (image.ErrFormat)", err)
	}
	// 帧序号以 1-based 出现在文案里, 任务日志才能指向坏帧。
	if !strings.Contains(err.Error(), "1") {
		t.Errorf("error %q 未点名第 1 帧", err)
	}
}
