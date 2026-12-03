package ai

import "github.com/XingfenD/tag_file/internal/model"

// RawSourceID resolves which task row stores the frame outputs behind this one:
// a refine run reads its first-pass source — already normalized to the original
// vision task — and every other task its own row. has_raw and the raw endpoint
// share this so they cannot disagree.
func RawSourceID(task *model.AITask) uint {
	if task.SourceTaskID != 0 {
		return task.SourceTaskID
	}
	return task.TaskID
}

// PackSuggestionFiles groups complete files into pages without exceeding the
// suggestion budget. A file larger than the budget gets its own page so it is
// never split or skipped.
func PackSuggestionFiles(files []SuggestionFileSummary, budget int) [][]SuggestionFileSummary {
	var pages [][]SuggestionFileSummary
	var current []SuggestionFileSummary
	var count int64
	for _, f := range files {
		if len(current) > 0 && count+f.Count > int64(budget) {
			pages = append(pages, current)
			current = nil
			count = 0
		}
		current = append(current, f)
		count += f.Count
	}
	if len(current) > 0 {
		pages = append(pages, current)
	}
	return pages
}
