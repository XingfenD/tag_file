package imghash

import (
	"fmt"
	"image"
	"os"

	// Frames arrive as JPEG from video extractors, and any image file may be a
	// PNG, so both decoders are registered here rather than at the call sites.
	_ "image/jpeg"
	_ "image/png"
)

// FrameError names which input frame failed and in which step ("read" for
// opening or reading the file, "decode" for decoding it). Callers own the
// user-facing wording.
type FrameError struct {
	Index int
	Path  string
	Op    string
	Err   error
}

func (e *FrameError) Error() string {
	return fmt.Sprintf("frame %d (%s): %s: %v", e.Index+1, e.Path, e.Op, e.Err)
}

func (e *FrameError) Unwrap() error { return e.Err }

// FilterSimilarFiles stream-decodes frame files on disk, drops near-duplicates
// within threshold, thins uniformly to maxFrames across the full clip, and
// reads back only the surviving files. Read and decode failures are returned
// as errors.
func FilterSimilarFiles(paths []string, threshold, maxFrames int) ([][]byte, error) {
	// Pass A: stream-decode every frame, comparing each hash against *all* the
	// kept ones: a scene that returns later (A→B→A) is a duplicate of A even
	// though it is far from B.
	type keptFrame struct {
		path string
		hash uint64
		src  int
	}
	distinct := make([]keptFrame, 0, len(paths))
	for i, path := range paths {
		f, err := os.Open(path)
		if err != nil {
			return nil, &FrameError{Index: i, Path: path, Op: "read", Err: err}
		}
		img, _, err := image.Decode(f)
		f.Close()
		if err != nil {
			return nil, &FrameError{Index: i, Path: path, Op: "decode", Err: err}
		}
		hash := DHash(img)
		duplicate := false
		for _, kept := range distinct {
			if Hamming(hash, kept.hash) < threshold {
				duplicate = true
				break
			}
		}
		if duplicate {
			continue
		}
		distinct = append(distinct, keptFrame{path: path, hash: hash, src: i})
	}

	// Pass B: thin to maxFrames only when there are more, then read back just
	// the winners.
	selected := distinct
	if len(distinct) > maxFrames {
		idx := ThinUniform(len(distinct), maxFrames)
		selected = make([]keptFrame, 0, len(idx))
		for _, i := range idx {
			selected = append(selected, distinct[i])
		}
	}
	kept := make([][]byte, 0, len(selected))
	for _, frame := range selected {
		data, err := os.ReadFile(frame.path)
		if err != nil {
			return nil, &FrameError{Index: frame.src, Path: frame.path, Op: "read", Err: err}
		}
		kept = append(kept, data)
	}
	return kept, nil
}
