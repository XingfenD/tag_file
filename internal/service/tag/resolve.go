package tag

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/XingfenD/tag_file/internal/service/serr"
)

// ResolveTagID turns a user-supplied tag reference (id or name) into a tag id.
// Numeric input passes through unchecked; a name must match exactly one tag,
// otherwise the error lists every match with its category so the caller can
// disambiguate by id.
func (s *Service) ResolveTagID(input string) (uint, error) {
	id, err := strconv.ParseUint(input, 10, 64)
	if err == nil {
		return uint(id), nil
	}
	tags, err := s.tagRepo.Find().ByName(input).Preload("Category").All()
	if err != nil {
		return 0, fmt.Errorf("查询标签失败: %w", err)
	}
	switch len(tags) {
	case 0:
		return 0, serr.NotFoundf("标签 '%s' 不存在", input)
	case 1:
		return tags[0].TagID, nil
	default:
		lines := make([]string, 0, len(tags)+1)
		lines = append(lines, fmt.Sprintf("标签 '%s' 存在多个匹配:", input))
		for _, t := range tags {
			lines = append(lines, fmt.Sprintf("  ID=%-4d 分类=%s", t.TagID, t.Category.CategoryName))
		}
		lines = append(lines, "请使用标签ID指定")
		return 0, serr.Invalidf("%s", strings.Join(lines, "\n"))
	}
}
