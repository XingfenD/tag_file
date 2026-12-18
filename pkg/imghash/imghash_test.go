package imghash_test

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"os"
	"path/filepath"
	"testing"

	"github.com/XingfenD/tag_file/pkg/imghash"
	"github.com/XingfenD/tag_file/pkg/imghash/imgtest"
)

// bandBrightness / renderFrame / encodeFrame / encodeFramePNG are the shared
// synthetic frames from pkg/imghash/imgtest; the aliases keep the assertions below
// reading as they are.
var (
	bandBrightness = imgtest.BandBrightness
	renderFrame    = imgtest.RenderFrame
	encodeFrame    = imgtest.EncodeFrame

	tintRed   = imgtest.TintRed
	tintBlue  = imgtest.TintBlue
	tintGreen = imgtest.TintGreen
	tintGray  = imgtest.TintGray
)

// writeFrames 把合成帧写进 t.TempDir(), 返回路径(按输入顺序)。
func writeFrames(t *testing.T, frames [][]byte) []string {
	t.Helper()
	dir := t.TempDir()
	paths := make([]string, 0, len(frames))
	for i, f := range frames {
		p := filepath.Join(dir, fmt.Sprintf("frame_%04d.jpg", i))
		if err := os.WriteFile(p, f, 0o644); err != nil {
			t.Fatalf("write frame: %v", err)
		}
		paths = append(paths, p)
	}
	return paths
}

// frameLens summarises a result for a failure message without dumping image
// bytes into the test log.
func frameLens(frames [][]byte) []int {
	lens := make([]int, 0, len(frames))
	for _, frame := range frames {
		lens = append(lens, len(frame))
	}
	return lens
}

func TestFilterSimilarFiles_DropsNearDuplicates(t *testing.T) {
	// 纯红、纯红(微噪 1 像素)、纯蓝、纯蓝、纯绿 → 保留 3 帧(红/蓝/绿)。
	plain := bandBrightness(0b0000_1111)
	noisy := func(x, y int) uint8 {
		if x == 30 && y == 32 {
			return 255
		}
		return plain(x, y)
	}
	blue := bandBrightness(0b1111_0000)
	green := bandBrightness(0b0011_0011)

	frames := [][]byte{
		encodeFrame(t, tintRed, plain),
		encodeFrame(t, tintRed, noisy),
		encodeFrame(t, tintBlue, blue),
		encodeFrame(t, tintBlue, blue),
		encodeFrame(t, tintGreen, green),
	}
	if bytes.Equal(frames[0], frames[1]) {
		t.Fatal("the noisy frame must differ in bytes from the first one")
	}

	got, err := imghash.FilterSimilarFiles(writeFrames(t, frames), 10, 10)
	if err != nil {
		t.Fatalf("FilterSimilarFiles: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("kept %d frames, want 3 (red/blue/green): %v", len(got), frameLens(got))
	}
	for i, want := range []int{0, 2, 4} {
		if !bytes.Equal(got[i], frames[want]) {
			t.Errorf("kept frame %d is not input frame %d", i, want)
		}
	}
}

func TestFilterSimilarFiles_AlwaysKeepsFirstAndCapsAtMax(t *testing.T) {
	// 8 帧互不相同 → threshold=10, maxFrames=3 → 恰好 3 帧, 且第 1 帧等于输入第 1 帧。
	frames := make([][]byte, 0, 8)
	for start := 0; start < 8; start++ {
		code := uint8(0b0000_1111<<uint(start)) | uint8(0b0000_1111>>(8-uint(start)))
		frames = append(frames, encodeFrame(t, tintGray, bandBrightness(code)))
	}

	// The eight codes are rotations of the same four bands, so any two of them
	// differ in at least two bands, i.e. in 16 of the 64 hash bits: the filter
	// would keep all eight and only maxFrames stops it at 3.
	got, err := imghash.FilterSimilarFiles(writeFrames(t, frames), 10, 3)
	if err != nil {
		t.Fatalf("FilterSimilarFiles: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("kept %d frames, want the 3 of maxFrames: %v", len(got), frameLens(got))
	}
	if !bytes.Equal(got[0], frames[0]) {
		t.Error("the first frame must always be kept")
	}

	// 单帧输入 → 原样返回 1 帧。
	one, err := imghash.FilterSimilarFiles(writeFrames(t, frames[:1]), 10, 3)
	if err != nil {
		t.Fatalf("FilterSimilarFiles(single): %v", err)
	}
	if len(one) != 1 || !bytes.Equal(one[0], frames[0]) {
		t.Fatalf("kept %d frames for a single-frame input, want that frame back", len(one))
	}

	// 空输入 → 返回空、无 error。
	none, err := imghash.FilterSimilarFiles([]string{}, 10, 3)
	if err != nil {
		t.Fatalf("FilterSimilarFiles(empty): %v", err)
	}
	if len(none) != 0 {
		t.Fatalf("kept %d frames for empty input, want 0", len(none))
	}
}

func TestFilterSimilarFiles_SceneReturnIsDedupedAgainstAllKept(t *testing.T) {
	// A→B→A: 第三个帧与「最后保留帧」B 距离大, 但与更早的 A 相同 → 必须丢弃。
	red := encodeFrame(t, tintRed, bandBrightness(0b0000_1111))
	blue := encodeFrame(t, tintBlue, bandBrightness(0b1111_0000))
	got, err := imghash.FilterSimilarFiles(writeFrames(t, [][]byte{red, blue, red}), 10, 10)
	if err != nil {
		t.Fatalf("FilterSimilarFiles: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("保留 %d 帧, want 2 (A/B, 切回的 A 被去重)", len(got))
	}
}

func TestFilterSimilarFiles_RejectsUndecodableFrame(t *testing.T) {
	// 不可解码的帧文件 → *FrameError(Op decode)，错误保持中性技术文案。
	paths := writeFrames(t, [][]byte{[]byte("not an image")})
	got, err := imghash.FilterSimilarFiles(paths, 10, 10)
	if err == nil {
		t.Fatalf("undecodable frame kept %d frames with no error, want an error", len(got))
	}
	if got != nil {
		t.Errorf("frames = %v, want nil next to an error", frameLens(got))
	}
	var fe *imghash.FrameError
	if !errors.As(err, &fe) {
		t.Fatalf("err = %v (%T), want *imghash.FrameError", err, err)
	}
	if fe.Op != "decode" || fe.Index != 0 || fe.Path != paths[0] {
		t.Errorf("FrameError = {Op:%q Index:%d Path:%q}, want {decode 0 %q}", fe.Op, fe.Index, fe.Path, paths[0])
	}
}

func TestThinUniform(t *testing.T) {
	cases := []struct {
		n, budget int
		want      []int
	}{
		{0, 10, []int{}},
		{3, 10, []int{0, 1, 2}},
		{10, 10, []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}},
		{8, 1, []int{0}},
		{10000, 100, nil}, // 下面单独断言形状
	}
	for _, c := range cases {
		got := imghash.ThinUniform(c.n, c.budget)
		if c.want != nil {
			if len(got) != len(c.want) {
				t.Fatalf("ThinUniform(%d,%d)=%v, want %v", c.n, c.budget, got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Fatalf("ThinUniform(%d,%d)=%v, want %v", c.n, c.budget, got, c.want)
				}
			}
			continue
		}
		if len(got) != c.budget || got[0] != 0 || got[len(got)-1] != c.n-1 {
			t.Fatalf("ThinUniform(%d,%d) 形状错: len=%d first=%d last=%d", c.n, c.budget, len(got), got[0], got[len(got)-1])
		}
		for i := 1; i < len(got); i++ {
			if got[i] <= got[i-1] {
				t.Fatalf("索引非严格升序: %v", got)
			}
		}
	}
}

func TestDHashAndHamming(t *testing.T) {
	// 同一图案重绘哈希稳定；不同带码的汉明距离 = 8 × 带差数。
	plain := bandBrightness(0b0000_1111)
	a := imghash.DHash(renderFrame(tintRed, plain))
	b := imghash.DHash(renderFrame(tintBlue, plain))
	if a != b {
		t.Errorf("same pattern under different tints: hash %016x != %016x", a, b)
	}
	other := imghash.DHash(renderFrame(tintRed, bandBrightness(0b1111_0000)))
	if d := imghash.Hamming(a, other); d != 64 {
		t.Errorf("Hamming(0b00001111, 0b11110000) = %d, want 64 (8 bands x 8 bits)", d)
	}
	if d := imghash.Hamming(a, a); d != 0 {
		t.Errorf("Hamming(a,a) = %d, want 0", d)
	}
}

// TestDHash_TinyImageIsDeterministic pins that an image smaller than the 9x8 grid
// still hashes stably: empty cells read as level 0 instead of 0/0 NaN.
func TestDHash_TinyImageIsDeterministic(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 3))
	for y := 0; y < 3; y++ {
		for x := 0; x < 4; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 40), G: uint8(y * 60), B: 90, A: 255})
		}
	}

	first := imghash.DHash(img)
	if first == 0 {
		t.Fatal("4x3 渐变图的哈希为 0：空单元格被算成 NaN，而不是 0")
	}
	for i := 0; i < 5; i++ {
		if again := imghash.DHash(img); again != first {
			t.Fatalf("同一个 4x3 图的哈希不稳定: %016x != %016x", again, first)
		}
	}
	if d := imghash.Hamming(first, first); d != 0 {
		t.Errorf("Hamming(first,first) = %d, want 0", d)
	}
}

// 快路径只换读取方式：非零/负 Min 的 SubImage（含越界裁剪与空交集）也必须与 At() 回退逐位一致。
func TestDHash_SubImageMatchesGenericFallback(t *testing.T) {
	rect := image.Rect(-10, -8, 30, 24)
	pattern := func(x, y int) uint8 {
		dx, dy := x-rect.Min.X, y-rect.Min.Y
		return uint8((dx*37 + dy*17 + (dx*dy)%53) % 256)
	}

	rgba := image.NewRGBA(rect)
	nrgba := image.NewNRGBA(rect)
	gray := image.NewGray(rect)
	gray16 := image.NewGray16(rect)
	ycc := image.NewYCbCr(rect, image.YCbCrSubsampleRatio420)
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			v := pattern(x, y)
			rgba.SetRGBA(x, y, color.RGBA{R: v, G: v / 2, B: 255 - v, A: 255})
			nrgba.SetNRGBA(x, y, color.NRGBA{R: 255 - v, G: v, B: v / 3, A: 255})
			gray.SetGray(x, y, color.Gray{Y: v})
			gray16.SetGray16(x, y, color.Gray16{Y: uint16(v) * 257})
			ycc.Y[(y-rect.Min.Y)*ycc.YStride+(x-rect.Min.X)] = v
		}
	}
	for i := range ycc.Cb {
		ycc.Cb[i] = 128
	}
	for i := range ycc.Cr {
		ycc.Cr[i] = 128
	}

	type subImager interface {
		SubImage(image.Rectangle) image.Image
	}
	images := []struct {
		name string
		img  subImager
	}{
		{"RGBA", rgba},
		{"NRGBA", nrgba},
		{"Gray", gray},
		{"Gray16", gray16},
		{"YCbCr", ycc},
	}
	subRects := []image.Rectangle{
		image.Rect(-4, -2, 22, 16),
		image.Rect(-100, -100, 15, 12),
		image.Rect(100, 100, 120, 120),
	}
	for _, tc := range images {
		for _, r := range subRects {
			sub := tc.img.SubImage(r)
			got := imghash.DHash(sub)
			want := imghash.DHash(struct{ image.Image }{sub})
			if got != want {
				t.Errorf("%s SubImage(%v): fast path %016x != generic %016x", tc.name, sub.Bounds(), got, want)
			}
		}
	}
}

// 快路径（YCbCr 直读 Y 平面 / RGBA 直读 Pix）与慢路径必须对同一图产出逐位相同的
// 哈希：类型分派只换读取方式，不许换亮度语义。JPEG 解码天然得到 *image.YCbCr，
// draw 转成 *image.RGBA 后走另一条快路径，两路再各自与 At() 回退路对照。
func TestDHash_FastPathsBitwiseMatchGeneric(t *testing.T) {
	jpegBytes := imgtest.EncodeFrame(t, imgtest.TintBlue, imgtest.BandBrightness(0b0001_1110))
	decoded, _, err := image.Decode(bytes.NewReader(jpegBytes))
	if err != nil {
		t.Fatalf("decode jpeg: %v", err)
	}
	ycc, ok := decoded.(*image.YCbCr)
	if !ok {
		t.Fatalf("jpeg decoded to %T, want *image.YCbCr", decoded)
	}

	rgba := image.NewRGBA(ycc.Bounds())
	draw.Draw(rgba, ycc.Bounds(), ycc, ycc.Bounds().Min, draw.Src)

	atOnly := struct{ image.Image }{ycc}
	atRGBA := struct{ image.Image }{rgba}

	if h := imghash.DHash(ycc); h != imghash.DHash(atOnly) {
		t.Errorf("YCbCr 快路径 %016x != At() 回退 %016x", h, imghash.DHash(atOnly))
	}
	if h := imghash.DHash(rgba); h != imghash.DHash(atRGBA) {
		t.Errorf("RGBA 快路径 %016x != At() 回退 %016x", h, imghash.DHash(atRGBA))
	}
	if imghash.DHash(ycc) != imghash.DHash(rgba) {
		t.Errorf("同图 YCbCr 路 %016x != RGBA 路 %016x", imghash.DHash(ycc), imghash.DHash(rgba))
	}
}
