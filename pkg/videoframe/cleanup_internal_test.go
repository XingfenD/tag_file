package videoframe

import (
	"os"
	"path/filepath"
	"testing"
)

// dir is unexported, so the real removal path can only be exercised in-package.
func TestExtractedFramesCleanupRemovesScratchDir(t *testing.T) {
	scratch := filepath.Join(t.TempDir(), "videoframe-scratch")
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		t.Fatal(err)
	}
	frames := &ExtractedFrames{Paths: []string{filepath.Join(scratch, "frame_0000.jpg")}, dir: scratch}
	frames.Cleanup()
	frames.Cleanup() // 幂等
	if _, err := os.Stat(scratch); !os.IsNotExist(err) {
		t.Fatalf("Cleanup 没有删掉 %s", scratch)
	}
}
