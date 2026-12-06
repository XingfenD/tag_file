package ai

// mergeRawTags deduplicates cross-frame raw tags while preserving first-seen
// order: exact (Category, Tag, Value) triples appear once, any valued row for a
// (Category, Tag) drops valueless rows of the same pair, and distinct values stay.
func mergeRawTags(raws []RawTag) []RawTag {
	// First pass: which (Category, Tag) pairs are already known to carry a value.
	// Collected up front because rule 2 looks at the whole file, not at the frames
	// that came before — an empty row in frame 1 still loses to a valued row from
	// frame 9.
	valued := make(map[[2]string]bool, len(raws))
	for _, raw := range raws {
		if raw.Value != "" {
			valued[[2]string{raw.Category, raw.Tag}] = true
		}
	}

	// Second pass: walk in order, keeping the first occurrence of each triple and
	// skipping the valueless rows of a pair that is represented by a valued one.
	merged := make([]RawTag, 0, len(raws))
	seen := make(map[[3]string]bool, len(raws))
	for _, raw := range raws {
		triple := [3]string{raw.Category, raw.Tag, raw.Value}
		if seen[triple] {
			continue
		}
		if raw.Value == "" && valued[[2]string{raw.Category, raw.Tag}] {
			continue
		}
		seen[triple] = true
		merged = append(merged, raw)
	}
	return merged
}
