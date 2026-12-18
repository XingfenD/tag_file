package file

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/XingfenD/tag_file/internal/service/serr"
	"github.com/XingfenD/tag_file/pkg/imgthumb"
)

// DefaultThumbSize is the maximum edge in pixels for generated thumbnails.
const DefaultThumbSize = imgthumb.DefaultSize

const previewThumbSize = 256

var allowedThumbSizes = [...]int{DefaultThumbSize, previewThumbSize}

func isAllowedThumbSize(size int) bool {
	for _, allowed := range allowedThumbSizes {
		if size == allowed {
			return true
		}
	}
	return false
}

// Thumbnail resolves a file by id and returns its cached thumbnail on disk,
// generating one on demand when missing or outdated.
func (s *Service) Thumbnail(ctx context.Context, id uint, size int) (*imgthumb.Result, error) {
	if size == 0 {
		size = DefaultThumbSize
	}
	if !isAllowedThumbSize(size) {
		return nil, serr.Invalidf("不支持的缩略图尺寸: %d", size)
	}

	f, err := s.FindByID(id)
	if err != nil {
		return nil, err
	}

	absPath := s.ResolveAbsPath(f.FilePath)
	res, err := s.thumbCache.GetOrCreate(ctx, f.FileID, absPath, size)
	if err != nil {
		switch {
		case errors.Is(err, os.ErrNotExist):
			return nil, serr.NotFoundf("文件不存在于磁盘")
		case errors.Is(err, imgthumb.ErrUnsupported):
			return nil, serr.Invalidf("该文件不支持生成缩略图")
		case errors.Is(err, imgthumb.ErrTooLarge):
			return nil, serr.Invalidf("图片尺寸超出缩略图限制")
		case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
			return nil, err
		default:
			return nil, fmt.Errorf("生成缩略图失败: %w", err)
		}
	}
	return &res, nil
}
