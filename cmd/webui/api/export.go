package api

import (
	"bytes"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// HandleExport streams a SQL dump as an attachment.
func (rt *Router) HandleExport(c *gin.Context) {
	var buf bytes.Buffer
	if err := rt.ExportSvc.ExportToSQL(&buf); err != nil {
		respondServiceErr(c, err)
		return
	}
	filename := fmt.Sprintf("tagfile_%s.sql", time.Now().Format("20060102_150405"))
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	c.Data(http.StatusOK, "application/sql", buf.Bytes())
}
