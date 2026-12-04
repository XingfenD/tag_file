package ai_test

// Shared synthetic-image helpers for the recognition pipeline tests. The frame
// synthesis lives in pkg/imghash/imgtest; these aliases keep the pipeline tests
// reading the way they always have.

import (
	"github.com/XingfenD/tag_file/pkg/imghash/imgtest"
)

var (
	bandBrightness = imgtest.BandBrightness
	encodeFrame    = imgtest.EncodeFrame

	tintRed   = imgtest.TintRed
	tintBlue  = imgtest.TintBlue
	tintGreen = imgtest.TintGreen
	tintGray  = imgtest.TintGray
)
