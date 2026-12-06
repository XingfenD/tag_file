package main

import (
	"bytes"
	"encoding/json"
	"html/template"
	"io/fs"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/cmd/webui/handlers"
	"golang.org/x/net/html"
)

// renderBase renders the whole document (sidebar included) for one page.
func renderBase(t *testing.T) string {
	t.Helper()
	files := append([]string{"templates/base.html", "templates/home.html"}, partialTemplates...)
	tmpl, err := template.New("base").Funcs(handlers.FuncMap).ParseFS(templateFS, files...)
	if err != nil {
		t.Fatalf("parse base: %v", err)
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "base", map[string]any{"Active": "home", "Nav": handlers.Nav()}); err != nil {
		t.Fatalf("render base: %v", err)
	}
	return buf.String()
}

// The page registry is the only place a page is declared: every template page
// is registered here, and every registry entry has a template file.
func TestPageRegistryCoversEveryPageTemplate(t *testing.T) {
	files, err := fs.ReadDir(templateFS, "templates")
	if err != nil {
		t.Fatalf("read templates: %v", err)
	}
	onDisk := map[string]bool{}
	for _, f := range files {
		name := f.Name()
		if f.IsDir() || !strings.HasSuffix(name, ".html") || name == "base.html" {
			continue
		}
		onDisk[strings.TrimSuffix(name, ".html")] = true
	}

	registered := map[string]bool{}
	for _, p := range handlers.Pages {
		registered[p.Name] = true
		if !onDisk[p.Name] {
			t.Errorf("page %q is registered without templates/%s.html", p.Name, p.Name)
		}
		if !strings.HasPrefix(p.Route, "/") {
			t.Errorf("page %q route = %q, want a leading slash", p.Name, p.Route)
		}
	}
	for name := range onDisk {
		if !registered[name] {
			t.Errorf("templates/%s.html is not in handlers.Pages", name)
		}
	}
}

// nodeClass/hasClass/findElementByClass walk parsed markup for this file's
// DOM assertions.
func nodeClass(n *html.Node) string {
	for _, a := range n.Attr {
		if a.Key == "class" {
			return a.Val
		}
	}
	return ""
}

func hasClass(n *html.Node, class string) bool {
	for _, c := range strings.Fields(nodeClass(n)) {
		if c == class {
			return true
		}
	}
	return false
}

func findElementByClass(root *html.Node, class string) *html.Node {
	var found *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if found != nil {
			return
		}
		if n.Type == html.ElementNode && hasClass(n, class) {
			found = n
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return found
}

// The sidebar is rendered from the registry, not hand-written.
func TestNavRendersFromRegistry(t *testing.T) {
	doc, err := html.Parse(strings.NewReader(renderBase(t)))
	if err != nil {
		t.Fatalf("parse rendered base: %v", err)
	}
	sidebar := findElementByClass(doc, "sidebar")
	if sidebar == nil {
		t.Fatal("rendered base has no .sidebar element")
	}
	navHrefs := map[string]string{}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			var href string
			for _, a := range n.Attr {
				if a.Key == "href" {
					href = a.Val
				}
			}
			if href != "" {
				var text strings.Builder
				var collect func(*html.Node)
				collect = func(c *html.Node) {
					if c.Type == html.TextNode {
						text.WriteString(c.Data)
					}
					for ch := c.FirstChild; ch != nil; ch = ch.NextSibling {
						collect(ch)
					}
				}
				collect(n)
				navHrefs[href] = strings.TrimSpace(text.String())
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(sidebar)

	for _, p := range handlers.Nav() {
		label, ok := navHrefs[p.Route]
		if !ok {
			t.Errorf("nav link for %q (%s) missing from rendered sidebar", p.Name, p.Route)
			continue
		}
		if !strings.Contains(label, p.NavLabel) {
			t.Errorf("nav link %q text = %q, want %q", p.Route, label, p.NavLabel)
		}
	}
	for _, p := range handlers.Pages {
		if !p.ShowInNav && p.NavLabel != "" {
			t.Errorf("page %q is hidden from nav but carries label %q", p.Name, p.NavLabel)
		}
	}
}

// 命令面板的入口清单由服务端从 handlers.Pages 注入；页面里不能再抄一份。
func TestBaseInjectsCommandItemsFromNav(t *testing.T) {
	body := renderBase(t)
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	var script string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if script != "" {
			return
		}
		if n.Type == html.ElementNode && n.Data == "script" && n.FirstChild != nil &&
			strings.Contains(n.FirstChild.Data, "TAGFILE_COMMAND_ITEMS") {
			script = n.FirstChild.Data
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	if script == "" {
		t.Fatal("base.html 没有注入 TAGFILE_COMMAND_ITEMS")
	}

	items := decodeCommandItems(t, script)
	if len(items) != len(handlers.Nav()) {
		t.Errorf("注入 %d 个命令入口, want %d (与 handlers.Nav 一一对应)", len(items), len(handlers.Nav()))
	}
	byHref := make(map[string]commandItem, len(items))
	for _, item := range items {
		byHref[item.Href] = item
	}
	for _, p := range handlers.Nav() {
		item, ok := byHref[p.Route]
		if !ok {
			t.Errorf("注入清单缺少 %q 的路由 %q", p.NavLabel, p.Route)
			continue
		}
		if item.Label != p.NavLabel {
			t.Errorf("路由 %q 的注入 label = %q, want %q", p.Route, item.Label, p.NavLabel)
		}
	}
}

// commandItem 是 base.html 注入命令面板的条目。
type commandItem struct {
	Label string `json:"label"`
	Hint  string `json:"hint"`
	Href  string `json:"href"`
}

// decodeCommandItems takes the JSON array assigned to TAGFILE_COMMAND_ITEMS:
// the decoder consumes exactly one value, so brackets elsewhere in the script
// cannot shift the slice.
func decodeCommandItems(t *testing.T, script string) []commandItem {
	t.Helper()
	marker := strings.Index(script, "TAGFILE_COMMAND_ITEMS")
	open := -1
	if marker >= 0 {
		open = strings.Index(script[marker:], "[")
	}
	if open < 0 {
		t.Fatalf("注入内容里没有数组字面量: %s", script)
	}
	var items []commandItem
	if err := json.NewDecoder(strings.NewReader(script[marker+open:])).Decode(&items); err != nil {
		t.Fatalf("解码 TAGFILE_COMMAND_ITEMS 失败: %v", err)
	}
	return items
}
