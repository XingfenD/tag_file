package ai_test

// Shared synthetic-image helpers for the recognition pipeline tests. The
// perceptual-hash algorithms and their fixtures live in pkg/imghash; what these
// helpers still serve is feeding the worker real decodable frames over a
// lightweight HTTP body.

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

// frameEdge is the side length of every synthesized frame. 64 keeps the eight
// 8-row bands below aligned with the JPEG block grid, so compression cannot turn
// a smooth gradient into a wobbly one and the perceived pattern of a frame is
// decided by its brightness function alone.
const frameEdge = 64

// bandBrightness builds a brightness function whose rows ramp down (bright on
// the left) where code has the bit set and ramp up elsewhere: two codes differing
// in n bands produce frames that look different in n bands.
func bandBrightness(code uint8) func(x, y int) uint8 {
	return func(x, y int) uint8 {
		level := uint8(uint32(x) * 255 / (frameEdge - 1))
		if code&(1<<uint(y*8/frameEdge)) == 0 {
			level = 255 - level
		}
		return level
	}
}

// renderFrame fills a frameEdge square with the tint scaled by
// brightness(x, y) at every pixel. Scaling only rescales the pattern, so the
// perceived structure is the brightness function whatever the colour is.
func renderFrame(tint color.RGBA, brightness func(x, y int) uint8) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, frameEdge, frameEdge))
	for y := 0; y < frameEdge; y++ {
		for x := 0; x < frameEdge; x++ {
			level := uint32(brightness(x, y))
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(uint32(tint.R) * level / 255),
				G: uint8(uint32(tint.G) * level / 255),
				B: uint8(uint32(tint.B) * level / 255),
				A: 255,
			})
		}
	}
	return img
}

// encodeFrame JPEG-encodes a tinted grayscale ramp built by renderFrame.
func encodeFrame(t *testing.T, tint color.RGBA, brightness func(x, y int) uint8) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, renderFrame(tint, brightness), nil); err != nil {
		t.Fatalf("encode frame: %v", err)
	}
	return buf.Bytes()
}

var (
	tintRed   = color.RGBA{R: 255, A: 255}
	tintBlue  = color.RGBA{B: 255, A: 255}
	tintGreen = color.RGBA{G: 255, A: 255}
	tintGray  = color.RGBA{R: 255, G: 255, B: 255, A: 255}
)

// frameLens summarises a result for a failure message without dumping image
// bytes into the test log.
func frameLens(frames [][]byte) []int {
	lens := make([]int, 0, len(frames))
	for _, frame := range frames {
		lens = append(lens, len(frame))
	}
	return lens
}
