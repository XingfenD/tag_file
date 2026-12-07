package file

import "github.com/XingfenD/tag_file/pkg/mediamime"

// RepairFileTypes rewrites non-MIME file_type rows to mediamime.TypeByExtension.
// The repository owns the one-shot marker, so every later startup is an O(1)
// primary-key lookup.
func (s *Service) RepairFileTypes() error {
	return s.fileRepo.RepairNonMIMETypes(mediamime.TypeByExtension)
}
