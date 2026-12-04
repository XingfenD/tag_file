package imghash_test

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/XingfenD/tag_file/pkg/imghash"
)

// frameEdge is the side length of every synthesized frame. 64 keeps the eight
// 8-row bands below aligned with the JPEG block grid, so compression cannot turn
// a smooth gradient into a wobbly one and the dHash of a frame is decided by its
// pattern alone.
const frameEdge = 64

// bandBrightness builds a brightness function whose rows ramp down (bright on
// the left) where code has the bit set and ramp up elsewhere. The dedupe filter
// samples eight rows of eight comparisons, so two codes differing in n bands
// produce frames whose hashes differ in 8n of the 64 bits.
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

// encodeFramePNG is the lossless twin of encodeFrame: single-pixel impulses
// survive into the decoded image instead of being smoothed away.
func encodeFramePNG(t *testing.T, tint color.RGBA, brightness func(x, y int) uint8) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, renderFrame(tint, brightness)); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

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

func TestFilterSimilarFiles_ImpulseNoiseOnSamplePointsIsStillDuplicate(t *testing.T) {
	plain := bandBrightness(0b0000_1111)
	// dHash 式单点采样的 72 个坐标: x*(63)/8, y*(63)/7。
	noisy := func(x, y int) uint8 {
		onGrid := false
		for gx := 0; gx < 9; gx++ {
			for gy := 0; gy < 8; gy++ {
				if x == gx*63/8 && y == gy*63/7 {
					onGrid = true
				}
			}
		}
		if onGrid {
			if plain(x, y) < 128 {
				return 255
			}
			return 0
		}
		return plain(x, y)
	}
	// PNG 无损: 脉冲原样保留, 单点哈希会翻位; box 平均稀释 ~1/56, 梯度符号不变。
	frames := [][]byte{encodeFramePNG(t, tintRed, plain), encodeFramePNG(t, tintRed, noisy)}
	got, err := imghash.FilterSimilarFiles(writeFrames(t, frames), 10, 10)
	if err != nil {
		t.Fatalf("FilterSimilarFiles: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("保留 %d 帧, want 1: 采样点脉冲噪声不该骗过区域平均哈希", len(got))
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

	// 8 帧全互异、maxFrames=3 → ThinUniform(8,3)=[0,3,7]: 薄化取的是全片
	// 均匀位置(含首尾), 不是前 3 帧, 否则远端场景永远进不了模型。
	if !bytes.Equal(got[1], frames[3]) {
		t.Error("薄化必须均匀覆盖: 第 2 个保留帧应是输入第 4 帧")
	}
	if !bytes.Equal(got[2], frames[7]) {
		t.Error("薄化必须覆盖尾帧: 第 3 个保留帧应是输入第 8 帧")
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
		{8, 3, []int{0, 3, 7}},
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

// TestDHash_TinyImageIsDeterministic pins that an image smaller than the 9x8
// grid — where some cells contain no pixels — still hashes to a stable value
// instead of computing 0/0 into NaN. Empty cells must read as level 0: the
// gradient below puts a brighter cell left of every empty one, so a NaN there
// would turn all those comparisons false and flatten the hash to 0.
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
