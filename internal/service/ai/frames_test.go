package ai_test

// Adapter tests only: the extractor's own behaviour (probing, interval
// adaptation, scene cuts, thinning, deadline attribution) is pinned in
// pkg/videoframe. What is left here is that the adapter still satisfies the
// pipeline's interface.

import (
	"github.com/XingfenD/tag_file/internal/service/ai"
)

// compile-time check: the adapter still hands out the pipeline's interface.
var _ ai.FrameExtractor = ai.NewFFmpegExtractor()
