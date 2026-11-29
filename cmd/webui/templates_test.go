package main

import (
	"bytes"
	"html/template"
	"io/fs"
	"regexp"
	"strings"
	"testing"
	"text/template/parse"

	"github.com/XingfenD/tag_file/cmd/webui/handlers"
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

// 图标系统的一致性闸门：sprite 里定义的每个 #i-<name> 都要有人调用，每个调用点
// （模板的 dict "Name"、JS 的 iconHtml('…')）也都要在 sprite 里存在。断链的 <use>
// 在浏览器里只是安静地画不出东西，所以只能由测试钉住。
func TestIconSpriteMatchesEveryUsage(t *testing.T) {
	sprite, err := templateFS.ReadFile("templates/partials/icons.html")
	if err != nil {
		t.Fatal(err)
	}
	defined := map[string]bool{}
	for _, m := range regexp.MustCompile(`id="i-([a-z0-9-]+)"`).FindAllStringSubmatch(string(sprite), -1) {
		defined[m[1]] = true
	}
	if len(defined) == 0 {
		t.Fatal("sprite 里一个图标都没有")
	}

	htmlBodies := map[string]string{}
	var jsBodies []string
	walk := func(fsys fs.FS, root, suffix string, isHTML bool) {
		if err := fs.WalkDir(fsys, root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(p, suffix) {
				return nil
			}
			b, readErr := fs.ReadFile(fsys, p)
			if readErr != nil {
				return readErr
			}
			if isHTML {
				htmlBodies[p] = string(b)
			} else {
				jsBodies = append(jsBodies, string(b))
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	walk(templateFS, "templates", ".html", true)
	walk(staticFS, "static/js", ".js", false)

	used := map[string]bool{}
	for p, body := range htmlBodies {
		for name := range templateIconNames(t, p, body) {
			used[name] = true
			if !defined[name] {
				t.Errorf("%s 调用了 sprite 里不存在的图标 i-%s", p, name)
			}
		}
	}
	for _, m := range regexp.MustCompile(`iconHtml\(\s*'([a-z0-9-]+)'\s*[,)]`).FindAllStringSubmatch(strings.Join(jsBodies, "\n"), -1) {
		used[m[1]] = true
		if !defined[m[1]] {
			t.Errorf("JS 调用了 sprite 里不存在的图标 i-%s", m[1])
		}
	}

	// iconForMime/iconForName 只返回裸名，由 JS 在运行时交给 iconHtml；
	// 只认这两个函数里的 return 字面量，避免无关字符串撞名把死图标放过去。
	utils, err := staticFS.ReadFile("static/js/core/utils.js")
	if err != nil {
		t.Fatal(err)
	}
	indirect := map[string]bool{}
	for _, fn := range []string{"iconForMime", "iconForName"} {
		for _, m := range regexp.MustCompile(`return\s+'([a-z0-9-]+)'`).FindAllStringSubmatch(functionBody(string(utils), fn), -1) {
			indirect[m[1]] = true
		}
	}

	for name := range defined {
		if used[name] || indirect[name] {
			continue
		}
		t.Errorf("sprite 里的 i-%s 没有任何调用点", name)
	}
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

// functionBody 截取 src 里 function <name>(...) 的函数体，用于只扫描这两个
// 间接映射函数，而不是整份 JS。
func functionBody(src, name string) string {
	start := strings.Index(src, "function "+name+"(")
	if start < 0 {
		return ""
	}
	rest := src[start:]
	if end := strings.Index(rest, "\n}"); end >= 0 {
		return rest[:end+2]
	}
	return rest
}
