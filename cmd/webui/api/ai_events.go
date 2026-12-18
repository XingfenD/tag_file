package api

import (
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// aiEventsHeartbeat is how often an idle SSE stream writes a comment heartbeat
// (`: keepalive`) to keep proxies from closing the connection without waking
// clients to refetch.
var aiEventsHeartbeat = 10 * time.Second

// aiEventsRetry is the reconnect delay advertised to EventSource clients.
const aiEventsRetry = 3 * time.Second

// HandleAIEvents 是 GET /api/ai/events：SSE 流，任务/建议状态每次变化推一条无载荷
// change 事件——语义是“重读列表”，分页接口仍是页面内容的唯一真源。连接时先推一条，
// 让新连/重连立即同步。
func (rt *Router) HandleAIEvents(c *gin.Context) {
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	// Disables proxy buffering (nginx and friends) so events reach the browser
	// as they are written rather than in one buffered lump.
	c.Writer.Header().Set("X-Accel-Buffering", "no")
	c.Writer.WriteHeader(http.StatusOK)

	// Subscribe before the initial event so a mutation landing between the
	// first write and the registration cannot slip through unnoticed.
	changes, cancel := rt.AISvc.SubscribeChange()
	defer cancel()

	send := func() bool {
		if _, err := fmt.Fprintf(c.Writer, "event: change\ndata: %d\n\n", time.Now().UnixMilli()); err != nil {
			return false
		}
		c.Writer.Flush()
		return true
	}
	// retry tells the browser how long to wait before reconnecting a dropped
	// stream; the reconnect itself then resyncs via the initial event below.
	fmt.Fprintf(c.Writer, "retry: %d\n\n", aiEventsRetry.Milliseconds())
	if !send() {
		return
	}

	ticker := time.NewTicker(aiEventsHeartbeat)
	defer ticker.Stop()

	ctx := c.Request.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case <-changes:
			if !send() {
				return
			}
		case <-ticker.C:
			if _, err := fmt.Fprint(c.Writer, ": keepalive\n\n"); err != nil {
				return
			}
			c.Writer.Flush()
		}
	}
}
