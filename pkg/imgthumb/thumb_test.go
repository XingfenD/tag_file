package imgthumb

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"golang.org/x/image/bmp"
)

func solidImage(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func encodeJPEGBytes(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

func encodePNGBytes(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

// injectEXIFOrientation inserts a minimal APP1 EXIF segment carrying the given
// Orientation value right after the JPEG SOI marker.
func injectEXIFOrientation(t *testing.T, jpegData []byte, orient uint16, bigEndian bool) []byte {
	t.Helper()
	if len(jpegData) < 2 || jpegData[0] != 0xFF || jpegData[1] != 0xD8 {
		t.Fatal("input is not a JPEG")
	}
	var bo binary.ByteOrder = binary.LittleEndian
	endianTag := []byte("II")
	if bigEndian {
		bo = binary.BigEndian
		endianTag = []byte("MM")
	}

	var tiff bytes.Buffer
	tiff.Write(endianTag)
	_ = binary.Write(&tiff, bo, uint16(0x002A))
	_ = binary.Write(&tiff, bo, uint32(8)) // IFD0 immediately after header
	_ = binary.Write(&tiff, bo, uint16(1)) // 1 entry
	_ = binary.Write(&tiff, bo, uint16(exifTagOrient))
	_ = binary.Write(&tiff, bo, uint16(exifTypeShort))
	_ = binary.Write(&tiff, bo, uint32(1))
	_ = binary.Write(&tiff, bo, orient)
	_ = binary.Write(&tiff, bo, uint16(0)) // padding
	_ = binary.Write(&tiff, bo, uint32(0)) // next IFD offset

	payload := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	var out bytes.Buffer
	out.Write(jpegData[:2])
	out.Write([]byte{0xFF, 0xE1})
	_ = binary.Write(&out, binary.BigEndian, uint16(len(payload)+2))
	out.Write(payload)
	out.Write(jpegData[2:])
	return out.Bytes()
}

func TestGenerateDownscalesAndPreservesAspect(t *testing.T) {
	src := solidImage(1200, 600, color.RGBA{R: 40, G: 120, B: 200, A: 255})
	raw := encodeJPEGBytes(t, src)

	out, ct, err := Generate(bytes.NewReader(raw), 128, 80, DefaultMaxPixels)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if ct != "image/jpeg" {
		t.Fatalf("content type = %q, want image/jpeg", ct)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("decode thumb config: %v", err)
	}
	if format != "jpeg" {
		t.Fatalf("format = %q, want jpeg", format)
	}
	if cfg.Width != 128 || cfg.Height != 64 {
		t.Fatalf("thumb dims = %dx%d, want 128x64", cfg.Width, cfg.Height)
	}
}

func TestGenerateDoesNotUpscaleSmallImage(t *testing.T) {
	src := solidImage(40, 30, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	raw := encodePNGBytes(t, src)

	out, ct, err := Generate(bytes.NewReader(raw), 128, 80, DefaultMaxPixels)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if ct != "image/jpeg" {
		t.Fatalf("content type = %q, want image/jpeg for opaque png", ct)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("decode thumb config: %v", err)
	}
	if cfg.Width != 40 || cfg.Height != 30 {
		t.Fatalf("thumb dims = %dx%d, want 40x30", cfg.Width, cfg.Height)
	}
}

func TestGeneratePreservesAlphaAsPNG(t *testing.T) {
	src := solidImage(300, 300, color.RGBA{R: 255, G: 0, B: 0, A: 128})
	raw := encodePNGBytes(t, src)

	out, ct, err := Generate(bytes.NewReader(raw), 128, 80, DefaultMaxPixels)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if ct != "image/png" {
		t.Fatalf("content type = %q, want image/png", ct)
	}
	decoded, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("decode png thumb: %v", err)
	}
	if decoded.Bounds().Dx() != 128 || decoded.Bounds().Dy() != 128 {
		t.Fatalf("dims = %v, want 128x128", decoded.Bounds())
	}
	_, _, _, a := decoded.At(64, 64).RGBA()
	if a == 0xFFFF {
		t.Fatalf("alpha = %d, want translucent", a)
	}
}

func TestGenerateSupportsGIFAndBMP(t *testing.T) {
	src := solidImage(256, 128, color.RGBA{R: 20, G: 180, B: 90, A: 255})

	var gifBuf bytes.Buffer
	if err := gif.Encode(&gifBuf, src, nil); err != nil {
		t.Fatalf("encode gif: %v", err)
	}
	if _, ct, err := Generate(bytes.NewReader(gifBuf.Bytes()), 128, 80, DefaultMaxPixels); err != nil || ct != "image/jpeg" {
		t.Fatalf("gif thumb: ct=%q err=%v", ct, err)
	}

	var bmpBuf bytes.Buffer
	if err := bmp.Encode(&bmpBuf, src); err != nil {
		t.Fatalf("encode bmp: %v", err)
	}
	if _, ct, err := Generate(bytes.NewReader(bmpBuf.Bytes()), 128, 80, DefaultMaxPixels); err != nil || ct != "image/jpeg" {
		t.Fatalf("bmp thumb: ct=%q err=%v", ct, err)
	}
}

func TestGenerateRespectsPixelLimitAndRejectsGarbage(t *testing.T) {
	src := solidImage(200, 200, color.RGBA{R: 1, G: 2, B: 3, A: 255})
	raw := encodePNGBytes(t, src)

	if _, _, err := Generate(bytes.NewReader(raw), 128, 80, 10_000); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("pixel limit err = %v, want ErrTooLarge", err)
	}
	if _, _, err := Generate(bytes.NewReader([]byte("not an image")), 128, 80, DefaultMaxPixels); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("garbage err = %v, want ErrUnsupported", err)
	}
}

func TestGenerateAppliesEXIFOrientation(t *testing.T) {
	// Landscape image (120x60) whose top-left quadrant is red and the rest is blue.
	img := solidImage(120, 60, color.RGBA{R: 0, G: 0, B: 255, A: 255})
	for y := 0; y < 30; y++ {
		for x := 0; x < 60; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 255, G: 0, B: 0, A: 255})
		}
	}
	baseJPEG := encodeJPEGBytes(t, img)

	for _, tc := range []struct {
		name      string
		orient    uint16
		bigEndian bool
		wantW     int
		wantH     int
		redX      int
		redY      int
	}{
		{name: "rot90-LE", orient: 6, bigEndian: false, wantW: 32, wantH: 64, redX: 28, redY: 4},
		{name: "rot90-BE", orient: 6, bigEndian: true, wantW: 32, wantH: 64, redX: 28, redY: 4},
		{name: "rot180-LE", orient: 3, bigEndian: false, wantW: 64, wantH: 32, redX: 56, redY: 26},
		{name: "rot270-BE", orient: 8, bigEndian: true, wantW: 32, wantH: 64, redX: 4, redY: 56},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withEXIF := injectEXIFOrientation(t, baseJPEG, tc.orient, tc.bigEndian)
			out, _, err := Generate(bytes.NewReader(withEXIF), 64, 95, DefaultMaxPixels)
			if err != nil {
				t.Fatalf("Generate: %v", err)
			}
			dec, err := jpeg.Decode(bytes.NewReader(out))
			if err != nil {
				t.Fatalf("decode: %v", err)
			}
			b := dec.Bounds()
			if b.Dx() != tc.wantW || b.Dy() != tc.wantH {
				t.Fatalf("dims = %dx%d, want %dx%d", b.Dx(), b.Dy(), tc.wantW, tc.wantH)
			}
			r, _, bl, _ := dec.At(tc.redX, tc.redY).RGBA()
			if r <= bl {
				t.Fatalf("pixel at (%d,%d) = (r=%d, b=%d), want red quadrant after orientation %d",
					tc.redX, tc.redY, r, bl, tc.orient)
			}
		})
	}
}

func TestCacheHitInvalidationAndCleanup(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "photo.png")
	if err := os.WriteFile(srcPath, encodePNGBytes(t, solidImage(400, 200, color.RGBA{R: 10, G: 20, B: 30, A: 255})), 0o644); err != nil {
		t.Fatalf("write v1: %v", err)
	}

	cache := NewCache(filepath.Join(dir, "thumbs"))
	ctx := context.Background()

	r1, err := cache.GetOrCreate(ctx, 7, srcPath, 128)
	if err != nil {
		t.Fatalf("GetOrCreate v1: %v", err)
	}
	stat1, err := os.Stat(r1.Path)
	if err != nil || stat1.Size() == 0 {
		t.Fatalf("cache file missing: %v", err)
	}

	// Second call hits the cached file directly.
	r2, err := cache.GetOrCreate(ctx, 7, srcPath, 128)
	if err != nil {
		t.Fatalf("GetOrCreate hit: %v", err)
	}
	if r2.Path != r1.Path || r2.ETag != r1.ETag {
		t.Fatalf("cache hit mismatch: %+v vs %+v", r2, r1)
	}

	// Modify source file (different size + newer mtime): old cached version is replaced.
	if err := os.WriteFile(srcPath, encodePNGBytes(t, solidImage(300, 300, color.RGBA{R: 200, G: 50, B: 10, A: 128})), 0o644); err != nil {
		t.Fatalf("write v2: %v", err)
	}
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(srcPath, future, future); err != nil {
		t.Fatalf("chtimes: %v", err)
	}

	r3, err := cache.GetOrCreate(ctx, 7, srcPath, 128)
	if err != nil {
		t.Fatalf("GetOrCreate v2: %v", err)
	}
	if r3.Path == r1.Path || r3.ETag == r1.ETag {
		t.Fatalf("expected new cache path and ETag after source edit")
	}
	if r3.ContentType != "image/png" {
		t.Fatalf("v2 content type = %q, want image/png", r3.ContentType)
	}
	if _, err := os.Stat(r1.Path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stale cache file %s still exists (err=%v)", r1.Path, err)
	}
}

func TestCacheSVGPassthroughAndCap(t *testing.T) {
	dir := t.TempDir()
	svgPath := filepath.Join(dir, "icon.svg")
	small := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"></svg>`)
	if err := os.WriteFile(svgPath, small, 0o644); err != nil {
		t.Fatalf("write svg: %v", err)
	}

	cache := NewCache(filepath.Join(dir, "thumbs"), WithMaxSVGBytes(100))
	res, err := cache.GetOrCreate(context.Background(), 3, svgPath, 128)
	if err != nil {
		t.Fatalf("small svg: %v", err)
	}
	if res.Path != svgPath || res.ContentType != "image/svg+xml" {
		t.Fatalf("svg result = %+v, want passthrough", res)
	}

	bigPath := filepath.Join(dir, "huge.svg")
	if err := os.WriteFile(bigPath, bytes.Repeat([]byte("a"), 200), 0o644); err != nil {
		t.Fatalf("write big svg: %v", err)
	}
	if _, err := cache.GetOrCreate(context.Background(), 4, bigPath, 128); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("big svg err = %v, want ErrTooLarge", err)
	}
}

func TestCacheConcurrentSingleflightAndContextCancel(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "big.png")
	if err := os.WriteFile(srcPath, encodePNGBytes(t, solidImage(600, 400, color.RGBA{R: 50, G: 90, B: 140, A: 255})), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	cache := NewCache(filepath.Join(dir, "thumbs"), WithConcurrency(2))

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := cache.GetOrCreate(cancelled, 9, srcPath, 128); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled ctx err = %v, want context.Canceled", err)
	}

	const workers = 8
	var wg sync.WaitGroup
	results := make([]Result, workers)
	errs := make([]error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			results[idx], errs[idx] = cache.GetOrCreate(context.Background(), 9, srcPath, 128)
		}(i)
	}
	wg.Wait()

	for i := 0; i < workers; i++ {
		if errs[i] != nil {
			t.Fatalf("worker %d failed: %v", i, errs[i])
		}
		if results[i].Path != results[0].Path || results[i].ETag != results[0].ETag {
			t.Fatalf("worker %d mismatch: %+v vs %+v", i, results[i], results[0])
		}
	}
}
