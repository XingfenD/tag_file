// Package imgtest synthesizes small decodable frames for tests that need real
// image bytes (recognition pipelines, perceptual-hash filters).
package imgtest

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

// Edge is the side length of every synthesized frame. 64 keeps the eight
// 8-row bands below aligned with the JPEG block grid, so compression cannot turn
// a smooth gradient into a wobbly one and the perceived pattern of a frame is
// decided by its brightness function alone.
const Edge = 64

// BandBrightness builds a brightness function whose rows ramp down (bright on
// the left) where code has the bit set and ramp up elsewhere: two codes differing
// in n bands produce frames that look different in n bands.
func BandBrightness(code uint8) func(x, y int) uint8 {
	return func(x, y int) uint8 {
		level := uint8(uint32(x) * 255 / (Edge - 1))
		if code&(1<<uint(y*8/Edge)) == 0 {
			level = 255 - level
		}
		return level
	}
}

// RenderFrame fills an Edge square with the tint scaled by brightness(x, y) at
// every pixel. Scaling only rescales the pattern, so the perceived structure is
// the brightness function whatever the colour is.
func RenderFrame(tint color.RGBA, brightness func(x, y int) uint8) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, Edge, Edge))
	for y := 0; y < Edge; y++ {
		for x := 0; x < Edge; x++ {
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

// EncodeFrame JPEG-encodes a tinted grayscale ramp built by RenderFrame.
func EncodeFrame(t *testing.T, tint color.RGBA, brightness func(x, y int) uint8) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, RenderFrame(tint, brightness), nil); err != nil {
		t.Fatalf("encode frame: %v", err)
	}
	return buf.Bytes()
}

// EncodeFramePNG is the lossless twin of EncodeFrame: single-pixel impulses
// survive into the decoded image instead of being smoothed away.
func EncodeFramePNG(t *testing.T, tint color.RGBA, brightness func(x, y int) uint8) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, RenderFrame(tint, brightness)); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

var (
	TintRed   = color.RGBA{R: 255, A: 255}
	TintBlue  = color.RGBA{B: 255, A: 255}
	TintGreen = color.RGBA{G: 255, A: 255}
	TintGray  = color.RGBA{R: 255, G: 255, B: 255, A: 255}
)
