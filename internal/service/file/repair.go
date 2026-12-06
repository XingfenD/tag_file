package file

import "github.com/XingfenD/tag_file/pkg/mediamime"

// RepairFileTypes rewrites "non-MIME" file_type rows (no "/" in the value) to
// mediamime.TypeByExtension. The repository owns the one-shot marker, so every
// later startup is an O(1) primary-key lookup instead of a full files table
// scan. Rows the fallback table does not know (.md and friends) and empty types
// recompute to themselves and are left untouched.
func (s *Service) RepairFileTypes() error {
	return s.fileRepo.RepairNonMIMETypes(mediamime.TypeByExtension)
}
