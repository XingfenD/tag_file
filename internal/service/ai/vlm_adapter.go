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

// providerError re-words a transport failure for the task log while keeping
// its cause reachable through errors.Is/errors.As.
type providerError struct {
	msg string
	err error
}

func (e *providerError) Error() string { return e.msg }

func (e *providerError) Unwrap() error { return e.err }

// wrapProviderError keeps the technical cause reachable through errors.Is/As
// while restoring the Chinese wording the service has always shown.
func wrapProviderError(provider string, err error) error {
	switch {
	case errors.Is(err, vlm.ErrMissingModel):
		return &providerError{msg: fmt.Sprintf("未配置 %s 模型名", provider), err: err}
	case errors.Is(err, vlm.ErrMissingBaseURL):
		return &providerError{msg: fmt.Sprintf("未配置 %s 服务地址", provider), err: err}
	case errors.Is(err, vlm.ErrEmptyResponse):
		return &providerError{msg: "模型返回空内容", err: err}
	}

	var statusErr *vlm.HTTPStatusError
	if errors.As(err, &statusErr) {
		return &providerError{
			msg: fmt.Sprintf("%s 返回状态码 %d: %s", provider, statusErr.StatusCode, vlm.Snippet(statusErr.Body)),
			err: statusErr,
		}
	}

	var decodeErr *vlm.DecodeError
	if errors.As(err, &decodeErr) {
		return &providerError{
			msg: fmt.Sprintf("解析 %s 响应失败: %v, 响应: %s", provider, decodeErr.Err, vlm.Snippet(decodeErr.Body)),
			err: decodeErr,
		}
	}

	var opErr *vlm.OpError
	if errors.As(err, &opErr) {
		var msg string
		switch opErr.Op {
		case vlm.OpEncode:
			msg = fmt.Sprintf("编码 %s 请求失败: %v", provider, opErr.Err)
		case vlm.OpCreate:
			msg = fmt.Sprintf("创建 %s 请求失败: %v", provider, opErr.Err)
		case vlm.OpSend:
			msg = fmt.Sprintf("请求 %s 失败: %v", provider, opErr.Err)
		case vlm.OpRead:
			msg = fmt.Sprintf("读取 %s 响应失败: %v", provider, opErr.Err)
		}
		if msg != "" {
			return &providerError{msg: msg, err: opErr}
		}
	}
	return err
}
