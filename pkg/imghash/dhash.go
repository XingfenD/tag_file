// Package imghash 提供纯标准库的图像感知哈希与帧去重：64 位 dHash、
// 汉明距离、均匀抽稀，以及基于它们的相似帧过滤。
package imghash

import (
	"image"
	"math/bits"
)

// The dHash grid: 9 averaged columns compared down to 8 bits per row, 8 rows,
// which is exactly the 64 bits of the hash. Averaging is done by hand so this
// stays within the standard library.
const (
	hashGridWidth  = 9
	hashGridHeight = 8
)

// DHash returns the perceptual hash of one decoded image: the average
// brightness of each rectangle in a 9x8 grid, reduced to "is this cell brighter
// than the one to its right". Only the sign of a difference matters, so a
// rescaled or slightly blurred frame keeps its hash — which is what makes it
// usable for deduplicating video frames. Each cell averages its whole source
// rectangle instead of sampling one point, diluting single-pixel impulses and
// JPEG ringing; that stability gives the hamming threshold its meaning.
func DHash(img image.Image) uint64 {
	rect := img.Bounds()
	width, height := rect.Dx(), rect.Dy()

	var level [hashGridHeight][hashGridWidth]float64
	for y := 0; y < hashGridHeight; y++ {
		// Integer boundaries: cell y covers rows [y*h/8, (y+1)*h/8), so the
		// last cell reaches the edge of the image.
		y0 := rect.Min.Y + y*height/hashGridHeight
		y1 := rect.Min.Y + (y+1)*height/hashGridHeight
		for x := 0; x < hashGridWidth; x++ {
			x0 := rect.Min.X + x*width/hashGridWidth
			x1 := rect.Min.X + (x+1)*width/hashGridWidth
			var sum float64
			var count int
			for py := y0; py < y1; py++ {
				for px := x0; px < x1; px++ {
					// Rec.601 luma. RGBA() returns 16-bit premultiplied
					// values, but the hash only compares neighbours of the
					// same image, so the scale and the alpha division are
					// irrelevant here.
					r, g, b, _ := img.At(px, py).RGBA()
					sum += 0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)
					count++
				}
			}
			// An image smaller than the 9x8 grid leaves some cells with no
			// pixels; a zero keeps the comparison deterministic instead of
			// dividing by zero into NaN.
			if count == 0 {
				continue
			}
			level[y][x] = sum / float64(count)
		}
	}

	var hash uint64
	for y := 0; y < hashGridHeight; y++ {
		for x := 0; x+1 < hashGridWidth; x++ {
			if level[y][x] > level[y][x+1] {
				hash |= 1 << uint(y*(hashGridWidth-1)+x)
			}
		}
	}
	return hash
}

// Hamming counts the bits the two hashes disagree on, i.e. how different two
// frames look.
func Hamming(a, b uint64) int {
	return bits.OnesCount64(a ^ b)
}
