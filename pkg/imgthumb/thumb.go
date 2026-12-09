// Package imgthumb generates and disk-caches bounded-size image thumbnails
// using pure Go decoders, EXIF orientation correction, and concurrency caps.
package imgthumb

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"io"

	_ "golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	DefaultSize        = 128
	DefaultQuality     = 80
	DefaultMaxPixels   = int64(100_000_000)
	DefaultMaxSVGBytes = int64(256 * 1024)
)

var (
	// ErrUnsupported indicates the input cannot be decoded as a supported image.
	ErrUnsupported = errors.New("unsupported image format")
	// ErrTooLarge indicates the source exceeds pixel or size safety limits.
	ErrTooLarge = errors.New("image exceeds safety limit")
)

// Generate decodes a raster image from r, downscales it to fit within
// maxEdge x maxEdge preserving aspect ratio, applies JPEG EXIF orientation,
// and encodes opaque results as JPEG or transparent results as PNG.
func Generate(r io.ReadSeeker, maxEdge, quality int, maxPixels int64) ([]byte, string, error) {
	if maxEdge <= 0 {
		maxEdge = DefaultSize
	}
	if quality <= 0 || quality > 100 {
		quality = DefaultQuality
	}
	if maxPixels <= 0 {
		maxPixels = DefaultMaxPixels
	}

	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return nil, "", fmt.Errorf("seek header: %w", err)
	}
	cfg, format, err := image.DecodeConfig(r)
	if err != nil {
		return nil, "", ErrUnsupported
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, "", ErrUnsupported
	}
	if int64(cfg.Width)*int64(cfg.Height) > maxPixels {
		return nil, "", ErrTooLarge
	}

	orient := 1
	if format == "jpeg" {
		if _, err := r.Seek(0, io.SeekStart); err == nil {
			orient = readJPEGOrientation(r)
		}
	}

	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return nil, "", fmt.Errorf("seek decode: %w", err)
	}
	src, _, err := image.Decode(r)
	if err != nil {
		return nil, "", ErrUnsupported
	}

	scaled := scaleDown(src, maxEdge)
	scaled = applyOrientation(scaled, orient)

	var buf bytes.Buffer
	if isOpaque(scaled) {
		if err := jpeg.Encode(&buf, scaled, &jpeg.Options{Quality: quality}); err != nil {
			return nil, "", fmt.Errorf("encode jpeg: %w", err)
		}
		return buf.Bytes(), "image/jpeg", nil
	}
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, scaled); err != nil {
		return nil, "", fmt.Errorf("encode png: %w", err)
	}
	return buf.Bytes(), "image/png", nil
}

func fitDimensions(sw, sh, maxEdge int) (int, int) {
	if sw <= maxEdge && sh <= maxEdge {
		return sw, sh
	}
	if sw >= sh {
		tw := maxEdge
		th := (sh*maxEdge + sw/2) / sw
		if th < 1 {
			th = 1
		}
		return tw, th
	}
	th := maxEdge
	tw := (sw*maxEdge + sh/2) / sh
	if tw < 1 {
		tw = 1
	}
	return tw, th
}

// scaleDown uses a two-stage resize (coarse nearest-neighbor to 4x target,
// then bilinear) so huge multi-megapixel inputs scale in milliseconds without
// aliasing artifacts.
func scaleDown(src image.Image, maxEdge int) *image.RGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	tw, th := fitDimensions(sw, sh, maxEdge)

	cur := src
	if sw > tw*4 || sh > th*4 {
		iw := min(sw, tw*4)
		ih := min(sh, th*4)
		mid := image.NewRGBA(image.Rect(0, 0, iw, ih))
		xdraw.NearestNeighbor.Scale(mid, mid.Bounds(), cur, cur.Bounds(), xdraw.Src, nil)
		cur = mid
	}

	dst := image.NewRGBA(image.Rect(0, 0, tw, th))
	xdraw.BiLinear.Scale(dst, dst.Bounds(), cur, cur.Bounds(), xdraw.Src, nil)
	return dst
}

func isOpaque(img *image.RGBA) bool {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	for y := 0; y < h; y++ {
		row := img.Pix[y*img.Stride : y*img.Stride+w*4]
		for i := 3; i < len(row); i += 4 {
			if row[i] != 0xFF {
				return false
			}
		}
	}
	return true
}
