package ai

import (
	"context"
	"errors"
	"fmt"

	"github.com/XingfenD/tag_file/pkg/vlm"
)

// providerClient adapts pkg/vlm's neutral Client to the pipeline's VisionClient
// seam: the transport already happened, this layer only words its failures for
// the task log and the review queue.
type providerClient struct {
	provider string
	inner    vlm.Client
}

// Recognize sends one prompt and its images through the configured provider.
func (c *providerClient) Recognize(ctx context.Context, prompt string, images [][]byte) (string, error) {
	answer, err := c.inner.Complete(ctx, prompt, images)
	if err != nil {
		return "", wrapProviderError(c.provider, err)
	}
	return answer, nil
}

// wrapProviderError keeps the technical cause reachable through errors.Is/As
// while restoring the Chinese wording the service has always shown.
func wrapProviderError(provider string, err error) error {
	switch {
	case errors.Is(err, vlm.ErrMissingModel):
		return fmt.Errorf("未配置 %s 模型名", provider)
	case errors.Is(err, vlm.ErrMissingBaseURL):
		return fmt.Errorf("未配置 %s 服务地址", provider)
	case errors.Is(err, vlm.ErrEmptyResponse):
		return errors.New("模型返回空内容")
	}

	var statusErr *vlm.HTTPStatusError
	if errors.As(err, &statusErr) {
		return fmt.Errorf("%s 返回状态码 %d: %s", provider, statusErr.StatusCode, bodySnippet(statusErr.Body))
	}

	var decodeErr *vlm.DecodeError
	if errors.As(err, &decodeErr) {
		return fmt.Errorf("解析 %s 响应失败: %w, 响应: %s", provider, decodeErr.Err, bodySnippet(decodeErr.Body))
	}

	var opErr *vlm.OpError
	if errors.As(err, &opErr) {
		switch opErr.Op {
		case vlm.OpEncode:
			return fmt.Errorf("编码 %s 请求失败: %w", provider, opErr.Err)
		case vlm.OpCreate:
			return fmt.Errorf("创建 %s 请求失败: %w", provider, opErr.Err)
		case vlm.OpSend:
			return fmt.Errorf("请求 %s 失败: %w", provider, opErr.Err)
		case vlm.OpRead:
			return fmt.Errorf("读取 %s 响应失败: %w", provider, opErr.Err)
		}
	}
	return err
}
