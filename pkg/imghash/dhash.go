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

// DHash 取 9x8 网格每格平均亮度与右邻比较得 64 位哈希：缩放与轻微模糊不改符号，
// 故可给视频帧去重；整块区域求均值而非单点采样，稀释像素级毛刺与 JPEG 振铃。
func DHash(img image.Image) uint64 {
	b := img.Bounds()
	switch m := img.(type) {
	case *image.YCbCr:
		return dHashGrid(b, grayCell(m.Y, m.YStride, b.Min))
	case *image.Gray:
		return dHashGrid(b, grayCell(m.Pix, m.Stride, b.Min))
	case *image.Gray16:
		return dHashGrid(b, func(x0, y0, x1, y1 int) (float64, int) {
			var sum int
			count := 0
			for y := y0; y < y1; y++ {
				offset := (y-b.Min.Y)*m.Stride + (x0-b.Min.X)*2
				row := m.Pix[offset : offset+(x1-x0)*2]
				for i := 0; i+1 < len(row); i += 2 {
					sum += int(row[i])<<8 | int(row[i+1])
					count++
				}
			}
			return float64(sum), count
		})
	case *image.RGBA:
		return dHashGrid(b, rgbaCell(m.Pix, m.Stride, b.Min))
	case *image.NRGBA:
		return dHashGrid(b, rgbaCell(m.Pix, m.Stride, b.Min))
	default:
		return dHashGrid(b, func(x0, y0, x1, y1 int) (float64, int) {
			var sum float64
			var count int
			for py := y0; py < y1; py++ {
				for px := x0; px < x1; px++ {
					r, g, b, _ := img.At(px, py).RGBA()
					sum += 0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)
					count++
				}
			}
			return sum, count
		})
	}
}

func grayCell(pix []byte, stride int, min image.Point) func(x0, y0, x1, y1 int) (float64, int) {
	return func(x0, y0, x1, y1 int) (float64, int) {
		var sum, count int
		for y := y0; y < y1; y++ {
			offset := (y-min.Y)*stride + (x0 - min.X)
			row := pix[offset : offset+(x1-x0)]
			sum += int(sumBytes(row))
			count += len(row)
		}
		return float64(sum), count
	}
}

// rgbaCell sums Rec.601 luma over a cell from the 8-bit R/G/B planes; the
// hash only compares neighbours of the same image, so the alpha division and
// the 16-bit scale of At().RGBA() are irrelevant.
func rgbaCell(pix []byte, stride int, min image.Point) func(x0, y0, x1, y1 int) (float64, int) {
	return func(x0, y0, x1, y1 int) (float64, int) {
		var sum float64
		var count int
		for y := y0; y < y1; y++ {
			offset := (y-min.Y)*stride + (x0-min.X)*4
			row := pix[offset : offset+(x1-x0)*4]
			for i := 0; i+3 < len(row); i += 4 {
				sum += 0.299*float64(row[i]) + 0.587*float64(row[i+1]) + 0.114*float64(row[i+2])
				count++
			}
		}
		return sum, count
	}
}

func sumBytes(row []byte) uint64 {
	var sum uint64
	for _, v := range row {
		sum += uint64(v)
	}
	return sum
}

func dHashGrid(b image.Rectangle, cellLuma func(x0, y0, x1, y1 int) (float64, int)) uint64 {
	width, height := b.Dx(), b.Dy()

	var level [hashGridHeight][hashGridWidth]float64
	for y := 0; y < hashGridHeight; y++ {
		// Integer boundaries: cell y covers rows [y*h/8, (y+1)*h/8), so the
		// last cell reaches the edge of the image.
		y0 := b.Min.Y + y*height/hashGridHeight
		y1 := b.Min.Y + (y+1)*height/hashGridHeight
		for x := 0; x < hashGridWidth; x++ {
			x0 := b.Min.X + x*width/hashGridWidth
			x1 := b.Min.X + (x+1)*width/hashGridWidth
			// An image smaller than the 9x8 grid leaves some cells with no
			// pixels; a zero keeps the comparison deterministic instead of
			// dividing by zero into NaN.
			if sum, count := cellLuma(x0, y0, x1, y1); count > 0 {
				level[y][x] = sum / float64(count)
			}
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
