package handlers

import (
	"fmt"
	"html/template"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/render"
)

var FuncMap = template.FuncMap{
	"dict": dict,
	"list": list,
}

// list 收拢为切片，供 partial 传有序条目：{{template "x" (dict "Items" (list ...))}}。
func list(v ...any) []any { return v }

// dict 把成对的字面量拼成 map[string]any，供 partial 传多参（{{template "x" (dict "K" "v" ...)}}）。
func dict(kv ...any) (map[string]any, error) {
	if len(kv)%2 != 0 {
		return nil, fmt.Errorf("dict: want even args, got %d", len(kv))
	}
	m := make(map[string]any, len(kv)/2)
	for i := 0; i < len(kv); i += 2 {
		k, ok := kv[i].(string)
		if !ok {
			return nil, fmt.Errorf("dict: key %d is not a string", i)
		}
		m[k] = kv[i+1]
	}
	return m, nil
}

type Server struct {
	pages map[string]*template.Template
}

func NewServer(pages map[string]*template.Template) *Server {
	return &Server{pages: pages}
}

func (s *Server) RegisterRoutes(r *gin.Engine) {
	for _, p := range Pages {
		r.GET(p.Route, s.handlePage(p))
	}
}

func (s *Server) handlePage(p PageDef) gin.HandlerFunc {
	return func(c *gin.Context) {
		s.Render(c, p.Name)
	}
}

// Render executes the page's template with no data: templates are pure
// static layout, every runtime value comes from /api/*.
func (s *Server) Render(c *gin.Context, page string) {
	tmpl := s.pages[page]
	if tmpl == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"ok": false, "msg": "template not found: " + page})
		return
	}
	c.Render(http.StatusOK, render.HTML{Template: tmpl, Data: nil})
}
