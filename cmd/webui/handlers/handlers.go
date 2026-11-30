package handlers

import (
	"fmt"
	"html/template"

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
	pages        map[string]*template.Template
	CoreVersion  string
	WebuiVersion string
}

func NewServer(pages map[string]*template.Template) *Server {
	return &Server{pages: pages}
}

func (s *Server) RegisterRoutes(r *gin.Engine) {
	for _, p := range Pages {
		r.GET(p.Route, s.HandlePage(p.Active, p.Name))
	}
	r.GET(RecommendRoute, s.HandleRecommend)
}

func (s *Server) HandlePage(active, page string) gin.HandlerFunc {
	return func(c *gin.Context) {
		s.Render(c, page, map[string]any{"Active": active})
	}
}

// HandleRecommend renders the detail page in recommend mode, where the file to
// tag is drawn at random instead of taken from the URL.
func (s *Server) HandleRecommend(c *gin.Context) {
	s.Render(c, "file_detail", map[string]any{"Active": "recommend", "Recommend": true})
}

func (s *Server) Render(c *gin.Context, page string, data map[string]any) {
	if data == nil {
		data = map[string]any{}
	}
	data["CoreVersion"] = s.CoreVersion
	data["WebuiVersion"] = s.WebuiVersion
	data["Nav"] = Nav()
	tmpl := s.pages[page]
	if tmpl == nil {
		c.String(500, "template not found: "+page)
		return
	}
	c.Render(200, render.HTML{Template: tmpl, Data: data})
}
