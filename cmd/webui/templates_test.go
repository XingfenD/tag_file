package main

import (
	"bytes"
	"html/template"
	"io/fs"
	"strings"
	"testing"
	"text/template/parse"

	"github.com/XingfenD/tag_file/cmd/webui/handlers"
	"golang.org/x/net/html"
)

// renderPageContent renders one page's content block from the real template
// files, so assertions run against markup the browser would receive rather
// than against the template source.
func renderPageContent(t *testing.T, page string) string {
	t.Helper()
	tmpl, err := template.New("page").Funcs(handlers.FuncMap).ParseFS(templateFS,
		"templates/"+page+".html", "templates/partials/*.html")
	if err != nil {
		t.Fatalf("parse %s: %v", page, err)
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "content", nil); err != nil {
		t.Fatalf("render %s: %v", page, err)
	}
	return buf.String()
}

func parseHTML(t *testing.T, page, out string) *html.Node {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(out))
	if err != nil {
		t.Fatalf("%s: parse rendered HTML: %v", page, err)
	}
	return doc
}

// 页面目录页由注册表驱动：任何渲染出 section rail 链接的页面，其每个
// data-target 都必须命中同一份渲染结果里的 id，否则点击只是改地址栏。
func TestSectionRailTargetsExist(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range handlers.Pages {
		if seen[p.Name] {
			continue
		}
		seen[p.Name] = true
		doc := parseHTML(t, p.Name, renderPageContent(t, p.Name))

		var targets []string
		ids := map[string]bool{}
		var walk func(*html.Node)
		walk = func(n *html.Node) {
			if n.Type == html.ElementNode {
				for _, a := range n.Attr {
					switch {
					case a.Key == "id":
						ids[a.Val] = true
					case a.Key == "data-target" && n.Data == "a":
						targets = append(targets, a.Val)
					}
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
		}
		walk(doc)
		for _, id := range targets {
			if !ids[id] {
				t.Errorf("%s: section link targets #%s, which the page does not render", p.Name, id)
			}
		}
	}
}

// 配置页目录由 sectionNav 驱动，且不挂 sticky 的 .section-nav。
func TestConfigNavUsesSectionNav(t *testing.T) {
	doc := parseHTML(t, "config", renderPageContent(t, "config"))
	aside := firstElementByClass(doc, "dir-sidebar")
	if aside == nil {
		t.Fatal("config: missing .dir-sidebar")
	}
	if got, _ := nodeAttr(aside, "x-data"); got != "sectionNav()" {
		t.Errorf("config: nav x-data = %q, want sectionNav()", got)
	}
	if hasClass(aside, "section-nav") {
		t.Error("config: rail nav must not carry sticky .section-nav")
	}
}

// 模板引用的每个图标都必须在 sprite 里存在：断链的 <use href="#i-x"> 在浏览器里
// 只是安静地画不出东西。
func TestTemplateIconsExistInSprite(t *testing.T) {
	defined := spriteIconNames(t)
	if len(defined) == 0 {
		t.Fatal("sprite 里一个图标都没有")
	}

	var templates []string
	checked := 0
	if err := fs.WalkDir(templateFS, "templates", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(p, ".html") {
			templates = append(templates, p)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	for _, p := range templates {
		body, err := fs.ReadFile(templateFS, p)
		if err != nil {
			t.Fatal(err)
		}
		for name := range templateIconNames(t, p, string(body)) {
			checked++
			if !defined[name] {
				t.Errorf("%s 调用了 sprite 里不存在的图标 i-%s", p, name)
			}
		}
	}
	if checked == 0 {
		t.Error("模板里没有找到任何图标引用 — 检查会空转通过")
	}
}

// spriteIconNames parses the sprite and returns every <symbol id="i-…"> name.
func spriteIconNames(t *testing.T) map[string]bool {
	t.Helper()
	sprite, err := templateFS.ReadFile("templates/partials/icons.html")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := html.Parse(strings.NewReader(string(sprite)))
	if err != nil {
		t.Fatalf("parse sprite: %v", err)
	}
	names := map[string]bool{}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "symbol" {
			for _, a := range n.Attr {
				if a.Key == "id" && strings.HasPrefix(a.Val, "i-") {
					names[strings.TrimPrefix(a.Val, "i-")] = true
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return names
}

// templateIconNames 解析模板源码，收集所有 dict "Name" <literal> 里的图标名。
// 用模板 AST 而不是正则，属性换行、加 Class/Label 参数都不会影响结果。
func templateIconNames(t *testing.T, name, body string) map[string]bool {
	t.Helper()
	tmpl, err := template.New(name).Funcs(handlers.FuncMap).Parse(body)
	if err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	names := map[string]bool{}
	for _, sub := range tmpl.Templates() {
		if sub.Tree == nil || sub.Tree.Root == nil {
			continue
		}
		walkIconDicts(sub.Tree.Root, names)
	}
	return names
}

func walkIconDicts(n parse.Node, names map[string]bool) {
	switch x := n.(type) {
	case *parse.ListNode:
		if x == nil {
			return
		}
		for _, c := range x.Nodes {
			walkIconDicts(c, names)
		}
	case *parse.ActionNode:
		iconDictNames(x.Pipe, names)
	case *parse.IfNode:
		iconDictNames(x.Pipe, names)
		walkIconDicts(x.List, names)
		walkIconDicts(x.ElseList, names)
	case *parse.RangeNode:
		iconDictNames(x.Pipe, names)
		walkIconDicts(x.List, names)
		walkIconDicts(x.ElseList, names)
	case *parse.WithNode:
		iconDictNames(x.Pipe, names)
		walkIconDicts(x.List, names)
		walkIconDicts(x.ElseList, names)
	case *parse.TemplateNode:
		iconDictNames(x.Pipe, names)
	}
}

func iconDictNames(p *parse.PipeNode, names map[string]bool) {
	if p == nil {
		return
	}
	for _, cmd := range p.Cmds {
		iconDictCommand(cmd.Args, names)
	}
}

// iconDictCommand 处理一条命令：{{dict "Name" "x"}} 直接出现，
// 或包在括号里作为 {{template "icon" (dict "Name" "x")}} 的参数。
func iconDictCommand(args []parse.Node, names map[string]bool) {
	if len(args) == 0 {
		return
	}
	if inner, ok := args[0].(*parse.PipeNode); ok {
		iconDictNames(inner, names)
		return
	}
	if len(args) < 3 {
		return
	}
	id, ok := args[0].(*parse.IdentifierNode)
	if !ok || id.Ident != "dict" {
		return
	}
	// dict 是 key/value 成对参数；Icon 走 empty partial，Name 走 icon partial。
	for i := 1; i+1 < len(args); i += 2 {
		key, ok := args[i].(*parse.StringNode)
		if !ok || (key.Text != "Name" && key.Text != "Icon") {
			continue
		}
		collectStringNodes(args[i+1], names)
	}
}

func collectStringNodes(n parse.Node, out map[string]bool) {
	switch x := n.(type) {
	case *parse.StringNode:
		out[x.Text] = true
	case *parse.PipeNode:
		for _, cmd := range x.Cmds {
			for _, a := range cmd.Args {
				collectStringNodes(a, out)
			}
		}
	}
}

func nodeAttr(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val, true
		}
	}
	return "", false
}

func hasClass(n *html.Node, cls string) bool {
	val, ok := nodeAttr(n, "class")
	if !ok {
		return false
	}
	for _, f := range strings.Fields(val) {
		if f == cls {
			return true
		}
	}
	return false
}

func countByClass(root *html.Node, cls string) int {
	n := 0
	var walk func(*html.Node)
	walk = func(cur *html.Node) {
		if cur.Type == html.ElementNode && hasClass(cur, cls) {
			n++
		}
		for c := cur.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return n
}

func firstElementByClass(root *html.Node, cls string) *html.Node {
	var found *html.Node
	var walk func(*html.Node)
	walk = func(cur *html.Node) {
		if found != nil {
			return
		}
		if cur.Type == html.ElementNode && hasClass(cur, cls) {
			found = cur
			return
		}
		for c := cur.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return found
}

// skeleton partial 承载 rows / cards / stage 三种形态及无障碍契约（role=status + aria-busy=true）。
func TestSkeletonPartialVariants(t *testing.T) {
	tmpl, err := template.New("skel").Funcs(handlers.FuncMap).ParseFS(templateFS, "templates/partials/skeleton.html")
	if err != nil {
		t.Fatalf("parse skeleton partial: %v", err)
	}
	render := func(data map[string]any) *html.Node {
		t.Helper()
		var buf bytes.Buffer
		if err := tmpl.ExecuteTemplate(&buf, "skeleton", data); err != nil {
			t.Fatalf("execute skeleton(%v): %v", data, err)
		}
		return parseHTML(t, "skeleton", buf.String())
	}

	rowsDoc := render(map[string]any{"Variant": "rows", "Count": 4, "Compact": true, "Show": "loading", "Id": "s-rows"})
	rowsRoot := firstElementByClass(rowsDoc, "skel")
	if rowsRoot == nil {
		t.Fatal("rows variant did not render .skel root")
	}
	if !hasClass(rowsRoot, "skel-rows") || !hasClass(rowsRoot, "skel-compact") {
		t.Errorf("rows root classes missing skel-rows/skel-compact")
	}
	if role, _ := nodeAttr(rowsRoot, "role"); role != "status" {
		t.Errorf("rows role = %q, want status", role)
	}
	if busy, _ := nodeAttr(rowsRoot, "aria-busy"); busy != "true" {
		t.Errorf("rows aria-busy = %q, want true", busy)
	}
	if show, _ := nodeAttr(rowsRoot, "x-show"); show != "loading" {
		t.Errorf("rows x-show = %q, want loading", show)
	}
	if id, _ := nodeAttr(rowsRoot, "id"); id != "s-rows" {
		t.Errorf("rows id = %q, want s-rows", id)
	}
	if got := countByClass(rowsDoc, "skel-row"); got != 4 {
		t.Errorf("rows count = %d, want 4", got)
	}

	cardsDoc := render(map[string]any{"Variant": "cards", "Count": 3, "Class": "skel-cards--stack"})
	cardsRoot := firstElementByClass(cardsDoc, "skel")
	if cardsRoot == nil || !hasClass(cardsRoot, "skel-cards") || !hasClass(cardsRoot, "skel-cards--stack") {
		t.Fatal("cards variant did not render .skel-cards with extra class")
	}
	if got := countByClass(cardsDoc, "skel-card"); got != 3 {
		t.Errorf("cards count = %d, want 3", got)
	}

	stageDoc := render(map[string]any{"Variant": "stage", "Show": "loading && !detail"})
	stageRoot := firstElementByClass(stageDoc, "skel-stage")
	if stageRoot == nil {
		t.Fatal("stage variant did not render .skel-stage root")
	}
	for _, cls := range []string{"wb-head", "stage-panel", "tag-panel"} {
		if firstElementByClass(stageRoot, cls) == nil {
			t.Errorf("stage skeleton missing workbench counterpart .%s", cls)
		}
	}
}

// 异步列表/详情/配置/搜索页均挂有对应形态的骨架屏占位，而非回退到空态文案。
func TestPagesRenderExpectedSkeletonVariants(t *testing.T) {
	want := map[string][]string{
		"file":        {"skel-rows"},
		"file_detail": {"skel-rows", "skel-stage"},
		"tag":         {"skel-rows"},
		"review":      {"skel-rows"},
		"config":      {"skel-rows", "skel-cards"},
		"search":      {"skel-rows", "skel-cards"},
	}
	for page, classes := range want {
		doc := parseHTML(t, page, renderPageContent(t, page))
		for _, cls := range classes {
			el := firstElementByClass(doc, cls)
			if el == nil {
				t.Errorf("%s: missing skeleton variant .%s", page, cls)
				continue
			}
			if busy, _ := nodeAttr(el, "aria-busy"); busy != "true" {
				t.Errorf("%s: .%s missing aria-busy=true", page, cls)
			}
		}
	}
}
