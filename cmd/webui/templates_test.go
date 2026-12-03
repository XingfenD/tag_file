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

// TestEmptyPartial verifies rendered DOM attributes and icon hrefs of the empty partial.
func TestEmptyPartial(t *testing.T) {
	renderDoc := func(data map[string]any) *html.Node {
		t.Helper()
		tmpl, err := template.New("t").Funcs(handlers.FuncMap).
			ParseFS(templateFS, "templates/partials/icon.html", "templates/partials/empty.html")
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := tmpl.ExecuteTemplate(&buf, "empty", data); err != nil {
			t.Fatal(err)
		}
		doc, err := html.Parse(&buf)
		if err != nil {
			t.Fatal(err)
		}
		return doc
	}

	findAttr := func(doc *html.Node, tag, key string) (string, bool) {
		var val string
		var found bool
		var walk func(*html.Node)
		walk = func(n *html.Node) {
			if found {
				return
			}
			if n.Type == html.ElementNode && (tag == "" || n.Data == tag) {
				for _, a := range n.Attr {
					if a.Key == key {
						val, found = a.Val, true
						return
					}
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
		}
		walk(doc)
		return val, found
	}

	doc := renderDoc(map[string]any{
		"Text": "暂无分类", "Icon": "layers",
		"Hint": "在上方添加第一个分类",
		"Show": "!loading && items.length === 0",
	})
	if v, ok := findAttr(doc, "div", "x-show"); !ok || v != "!loading && items.length === 0" {
		t.Errorf("x-show = (%q, %v), want !loading && items.length === 0", v, ok)
	}
	if v, ok := findAttr(doc, "use", "href"); !ok || v != "#i-layers" {
		t.Errorf("icon href = (%q, %v), want #i-layers", v, ok)
	}
	if findElementByClass(doc, "empty-hint") == nil {
		t.Error("expected .empty-hint element")
	}

	doc = renderDoc(map[string]any{"TextExpr": "error", "Show": "error"})
	if v, ok := findAttr(doc, "", "x-text"); !ok || v != "error" {
		t.Errorf("x-text = (%q, %v), want error", v, ok)
	}

	doc = renderDoc(map[string]any{"Text": "空"})
	if v, ok := findAttr(doc, "use", "href"); !ok || v != "#i-warning" {
		t.Errorf("default icon href = (%q, %v), want #i-warning", v, ok)
	}
	if _, ok := findAttr(doc, "div", "x-show"); ok {
		t.Error("plain render should not carry x-show")
	}
	if findElementByClass(doc, "empty-hint") != nil {
		t.Error("plain render should not render .empty-hint")
	}
}

// TestInlineEditCellPartial verifies the rendered Alpine bindings via parsed DOM.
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
	doc, err := html.Parse(&buf)
	if err != nil {
		t.Fatal(err)
	}
	var xdata, blur, xref string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			for _, a := range n.Attr {
				switch a.Key {
				case "x-data":
					xdata = a.Val
				case "@blur":
					blur = a.Val
				case "x-ref":
					xref = a.Val
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	if xdata != "inlineEdit({ value: item.name, onSave: (v) => updateCategory(item, { name: v }) })" {
		t.Errorf("x-data = %q", xdata)
	}
	if blur != "editing && save()" {
		t.Errorf("@blur = %q, want editing && save()", blur)
	}
	if xref != "input" {
		t.Errorf("x-ref = %q, want input", xref)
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

func renderPager(t *testing.T) string {
	t.Helper()
	tmpl, err := template.New("t").Funcs(handlers.FuncMap).ParseFS(templateFS,
		"templates/partials/icons.html",
		"templates/partials/icon.html",
		"templates/partials/pager.html")
	if err != nil {
		t.Fatal(err)
	}
	data := map[string]any{"P": "pagination", "Fn": "goToPage", "Id": "pager-test"}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "pager", data); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestPagerStructure(t *testing.T) {
	doc, err := html.Parse(strings.NewReader(renderPager(t)))
	if err != nil {
		t.Fatal(err)
	}
	var nav *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "nav" {
			for _, a := range n.Attr {
				if a.Key == "class" && a.Val == "pagination" {
					nav = n
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	if nav == nil {
		t.Fatal("pager rendered no nav.pagination")
	}

	var steps int
	var pageExpr string
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			class := ""
			for _, a := range n.Attr {
				if a.Key == "class" {
					class = a.Val
				}
				if a.Key == "x-for" && strings.Contains(a.Val, "pagerPages") {
					pageExpr = a.Val
				}
			}
			if n.Data == "button" && strings.Contains(class, "page-step") {
				steps++
				label := ""
				for _, a := range n.Attr {
					if a.Key == "aria-label" {
						label = a.Val
					}
				}
				if label == "" {
					t.Errorf("page-step button has no aria-label: %v", n.Attr)
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(nav)
	if steps != 4 {
		t.Fatalf("page-step buttons = %d, want first/prev/next/last", steps)
	}
	if !strings.Contains(pageExpr, "pagerPages(pagination.page, pagination.total_pages)") {
		t.Errorf("page-number x-for = %q, want pagerPages(pagination.page, pagination.total_pages)", pageExpr)
	}
}

// Modal autocomplete fields must not also render the default plain text input,
// and tag suggestion rows only show a category suffix when t.cat is non-empty.
func TestBaseModalAutocompleteExcludesDefaultInput(t *testing.T) {
	baseRaw, err := templateFS.ReadFile("templates/base.html")
	if err != nil {
		t.Fatal(err)
	}
	baseDoc, err := html.Parse(strings.NewReader(string(baseRaw)))
	if err != nil {
		t.Fatalf("parse base.html: %v", err)
	}
	foundDefaultInputGuard := false
	var walkBase func(*html.Node)
	walkBase = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "template" {
			for _, a := range n.Attr {
				if a.Key == "x-if" && strings.Contains(a.Val, "f.type === 'text'") {
					if !strings.Contains(a.Val, "!f.autocomplete") {
						t.Errorf("default modal input x-if = %q, want !f.autocomplete guard", a.Val)
					}
					foundDefaultInputGuard = true
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walkBase(c)
		}
	}
	walkBase(baseDoc)
	if !foundDefaultInputGuard {
		t.Fatal("base.html has no default modal text input template guard")
	}

	tagSearchRaw, err := templateFS.ReadFile("templates/partials/tag_search.html")
	if err != nil {
		t.Fatal(err)
	}
	tsDoc, err := html.Parse(strings.NewReader(string(tagSearchRaw)))
	if err != nil {
		t.Fatalf("parse tag_search.html: %v", err)
	}
	foundCatShow := false
	var walkTS func(*html.Node)
	walkTS = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "small" {
			for _, a := range n.Attr {
				if a.Key == "x-show" && a.Val == "t.cat" {
					foundCatShow = true
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walkTS(c)
		}
	}
	walkTS(tsDoc)
	if !foundCatShow {
		t.Error("tag_search.html category <small> missing x-show=\"t.cat\"")
	}
}
