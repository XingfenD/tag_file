package ai

import (
	"errors"
	"fmt"

	"github.com/XingfenD/tag_file/pkg/imghash"
)

// FilterSimilarFrames 按时间序遍历帧文件，丢弃与已保留帧相似的（10 秒静帧花 1 帧，
// 不是 10 次调用）；感知哈希与抽稀在 pkg/imghash，这里只把其中性错误换成任务日志与
// 审核队列的中文文案。threshold 与 maxFrames 取自 Settings()（已含回落）。
func FilterSimilarFrames(paths []string, threshold int, maxFrames int) ([][]byte, error) {
	kept, err := imghash.FilterSimilarFiles(paths, threshold, maxFrames)
	if err != nil {
		return nil, frameError(err)
	}
	return kept, nil
}

// frameError words a pkg/imghash failure the way the rest of the pipeline
// reports a frame problem, keeping the original error reachable through
// errors.Is/As.
func frameError(err error) error {
	var frameErr *imghash.FrameError
	if !errors.As(err, &frameErr) {
		return err
	}
	if frameErr.Op == "read" {
		return fmt.Errorf("读取帧文件 %s 失败: %w", frameErr.Path, frameErr.Err)
	}
	return fmt.Errorf("第 %d 帧解码失败: %w", frameErr.Index+1, frameErr.Err)
}
