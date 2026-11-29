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

// FrameError names which input frame failed and in which step ("decode" for
// the hashing pass, "read" for the read-back pass). Callers own the user-facing
// wording.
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

// FilterSimilarFiles walks the frame files in order and drops the ones that
// look like a frame it already kept: a scene held for ten seconds costs one
// frame, not ten downstream calls. Frames stay on disk while this happens — each
// path is decoded in turn and only the (path, hash) pair is remembered — so a
// dropped frame never cost its bytes a place in memory.
//
// Every frame is decoded even after maxFrames are in: stopping early would let
// the thinning choose among only the first maxFrames distinct frames, and
// scenes appearing later would never reach the caller. When more than maxFrames
// survive, ThinUniform picks a spread (first, last, evenly in between) and
// exactly those files are read back.
//
// A frame that cannot be decoded is an error rather than a skip: silently
// dropping it would hide an upstream extraction failure.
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
			return nil, &FrameError{Index: i, Path: path, Op: "decode", Err: err}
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
