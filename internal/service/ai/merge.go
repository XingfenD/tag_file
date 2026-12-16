package ai

// mergeRawTags deduplicates cross-frame raw tags while preserving first-seen
// order: exact (Category, Tag, Value) triples appear once, any valued row for a
// (Category, Tag) drops valueless rows of the same pair, and distinct values stay.
func mergeRawTags(raws []RawTag) []RawTag {
	// First pass: which (Category, Tag) pairs already carry a value; rule 2 looks
	// at the whole file, not just preceding frames, so a valued later frame wins.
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
