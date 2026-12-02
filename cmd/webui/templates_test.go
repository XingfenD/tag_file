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

// empty partial 的 dict 方言渲染门：x-show/x-text 表达式经 html/template
// 属性转义后必须仍可被浏览器/Alpine 还原。
func TestEmptyPartial(t *testing.T) {
	render := func(data map[string]any) string {
		tmpl, err := template.New("t").Funcs(handlers.FuncMap).
			ParseFS(templateFS, "templates/partials/icon.html", "templates/partials/empty.html")
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := tmpl.ExecuteTemplate(&buf, "empty", data); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}

	out := render(map[string]any{
		"Text": "暂无分类", "Icon": "layers",
		"Hint": "在上方添加第一个分类",
		"Show": "!loading && items.length === 0",
	})
	for _, want := range []string{`x-show="!loading &amp;&amp; items.length === 0"`, `href="#i-layers"`, "empty-hint", "暂无分类"} {
		if !strings.Contains(out, want) {
			t.Errorf("dict render missing %q in %s", want, out)
		}
	}

	out = render(map[string]any{"TextExpr": "error", "Show": "error"})
	if !strings.Contains(out, `x-text="error"`) {
		t.Errorf("TextExpr render missing x-text in %s", out)
	}

	out = render(map[string]any{"Text": "空"})
	if !strings.Contains(out, `href="#i-warning"`) {
		t.Errorf("default icon missing in %s", out)
	}
	for _, absent := range []string{"x-show", "empty-hint"} {
		if strings.Contains(out, absent) {
			t.Errorf("plain render should not contain %q: %s", absent, out)
		}
	}
}

// inlineEditCell partial：Alpine 表达式经 html/template 属性转义后，浏览器实体还原
// 必须原样交回 Alpine。
func TestInlineEditCellPartial(t *testing.T) {
	tmpl, err := template.New("t").Funcs(handlers.FuncMap).
		ParseFS(templateFS, "templates/partials/inline_edit.html")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	data := map[string]any{
		"Value":  "item.name",
		"OnSave": "(v) => updateCategory(item, { name: v })",
	}
	if err := tmpl.ExecuteTemplate(&buf, "inlineEditCell", data); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	t.Logf("rendered:\n%s", out)
	for _, want := range []string{
		`inlineEdit({ value: item.name, onSave: (v) =&gt; updateCategory(item, { name: v }) })`,
		`@blur="editing && save()"`,
		`x-ref="input"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("render missing %q", want)
		}
	}
}

// 模板引用的每个图标都必须在 sprite 里存在：断链的 <use href="#i-x"> 在浏览器里
// 只是安静地画不出东西。JS 侧的 iconHtml/iconForMime/iconForName 由
// tests/js/utils.test.mjs 实际执行后比对同一份 sprite 名单。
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

// tagSearchField 的输入框失焦即收起联想列表：模板必须把 blur 绑定到
// tagSearch 组件的 close（清理 open/highlight），否则点走焦点后列表常驻。
func TestTagSearchFieldClosesOnBlur(t *testing.T) {
	tmpl, err := template.New("t").Funcs(handlers.FuncMap).
		ParseFS(templateFS, "templates/partials/tag_search.html")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	err = tmpl.ExecuteTemplate(&buf, "tagSearchField", map[string]any{
		"DataExpr":    "tags: () => allTags",
		"OnPicked":    "onPicked($event.detail)",
		"Placeholder": "搜索标签...",
		"OnInput":     "render",
		"KeyPrefix":   "dt",
	})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := html.Parse(strings.NewReader(buf.String()))
	if err != nil {
		t.Fatalf("parse rendered partial: %v", err)
	}
	var input *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if input == nil && n.Type == html.ElementNode && n.Data == "input" {
			input = n
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	if input == nil {
		t.Fatal("tagSearchField rendered no input")
	}
	for _, a := range input.Attr {
		if a.Key == "@blur" {
			if a.Val != "close" {
				t.Errorf("@blur bound to %q, want close", a.Val)
			}
			return
		}
	}
	t.Error("tagSearchField input is not bound to close on blur")
}

func renderPager(t *testing.T, unit string) string {
	t.Helper()
	tmpl, err := template.New("t").Funcs(handlers.FuncMap).ParseFS(templateFS, "templates/partials/pager.html")
	if err != nil {
		t.Fatal(err)
	}
	data := map[string]any{"P": "pagination", "Fn": "goToPage"}
	if unit != "" {
		data["Unit"] = unit
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "pager", data); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestPagerUnit(t *testing.T) {
	for _, tc := range []struct{ unit, wantUnit string }{
		{"", ""},
		{"个文件", "个文件"},
	} {
		doc, err := html.Parse(strings.NewReader(renderPager(t, tc.unit)))
		if err != nil {
			t.Fatal(err)
		}
		var expr string
		var walk func(*html.Node)
		walk = func(n *html.Node) {
			if n.Type == html.ElementNode && n.Data == "span" {
				var isPageInfo bool
				for _, a := range n.Attr {
					if a.Key == "class" && a.Val == "page-info" {
						isPageInfo = true
					}
				}
				if isPageInfo {
					for _, a := range n.Attr {
						if a.Key == "x-text" {
							expr = a.Val
						}
					}
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
		}
		walk(doc)
		if !strings.Contains(expr, "pagination.total") {
			t.Errorf("page-info x-text = %q, want it to reference pagination.total", expr)
		}
		if tc.wantUnit != "" && !strings.Contains(expr, tc.wantUnit) {
			t.Errorf("page-info x-text = %q, want unit %q", expr, tc.wantUnit)
		}
	}
}

// review.html 必须把「个文件」传给待审建议分页；渲染后检查分页节点的
// 数据契约，不依赖整句文案。
func TestReviewSuggestionPagerUsesFileUnit(t *testing.T) {
	files := append([]string{"templates/review.html"}, partialTemplates...)
	tmpl, err := template.New("t").Funcs(handlers.FuncMap).ParseFS(templateFS, files...)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "content", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	doc, err := html.Parse(strings.NewReader(buf.String()))
	if err != nil {
		t.Fatal(err)
	}

	var walk func(*html.Node)
	var pager *html.Node
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			for _, a := range n.Attr {
				if a.Key == "id" && a.Val == "ai-sug-pagination" {
					pager = n
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	if pager == nil {
		t.Fatal("review content has no suggestion pager")
	}

	var expr string
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "span" {
			isPageInfo := false
			for _, a := range n.Attr {
				if a.Key == "class" && a.Val == "page-info" {
					isPageInfo = true
				}
			}
			if isPageInfo {
				for _, a := range n.Attr {
					if a.Key == "x-text" {
						expr = a.Val
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(pager)
	if !strings.Contains(expr, "个文件") {
		t.Errorf("suggestion pager x-text = %q, want unit 个文件", expr)
	}
}
