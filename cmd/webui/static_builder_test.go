package main

import (
	"bytes"
	"html/template"
	"io/fs"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/cmd/webui/handlers"
)

// 单源门禁：搜索构建器的行 DOM 骨架只存在于 Go partial 原型（search.html 的
// qb-proto-* 模板），main.js 克隆并替换标记 token；禁止手写骨架字符串回流。
func TestSearchBuilderSingleSource(t *testing.T) {
	read := func(fsys fs.FS, p string) string {
		b, err := fs.ReadFile(fsys, p)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	js := read(staticFS, "static/js/pages/search/main.js")
	for _, lit := range []string{
		`aria-activedescendant="open && highlight`,
		`<div class="dropdown select-menu-list"`,
		`<small x-text="' (' + (t.cat`,
	} {
		if strings.Contains(js, lit) {
			t.Errorf("main.js still hand-codes the builder skeleton: %q", lit)
		}
	}
	if !strings.Contains(js, "__QBCFG__") {
		t.Error(`main.js missing the "__QBCFG__" marker protocol`)
	}

	html := read(templateFS, "templates/search.html")
	for _, tc := range []struct{ id, tmpl string }{
		{"qb-proto-tagsearch", `{{template "tagSearchField"`},
		{"qb-proto-selectmenu", `{{template "selectMenuField"`},
	} {
		start := strings.Index(html, `<template id="`+tc.id+`">`)
		if start < 0 {
			t.Errorf("search.html missing prototype <%s>", tc.id)
			continue
		}
		end := strings.Index(html[start:], "</template>")
		if end < 0 || !strings.Contains(html[start:start+end], tc.tmpl) {
			t.Errorf("prototype <%s> does not render %s", tc.id, tc.tmpl)
		}
	}
}

// recommend 模式的模板绑定必须被 recommend 短路或 x-if 挡在求值之外：
// 流水线的状态字段挂在 recommendMixin 上，非推荐实例没有这些属性，
// x-show 只隐藏不移除卡内绑定，照样会在 init 时抛 ReferenceError。
func TestRecommendModeGating(t *testing.T) {
	b, err := templateFS.ReadFile("templates/file_detail.html")
	if err != nil {
		t.Fatal(err)
	}
	html := string(b)
	if strings.Contains(html, `x-show="recommend"`) {
		t.Error(`wb-pipeline must be a <template x-if="recommend"> block: x-show keeps evaluating its inner bindings`)
	}
	for _, want := range []string{
		`x-show="loading || error || (recommend && recEmpty)"`,
		`!loading && recommend && recEmpty`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("file_detail.html missing recommend short-circuit %q", want)
		}
	}
}

// 渲染门：search.html 原型用的 partial 参数必须原样落进渲染产物（html/template
// 的 class 过滤器等若改写 token，克隆链会静默断在浏览器里，源码 contains 查不出）。
func TestSearchBuilderPrototypeRender(t *testing.T) {
	cases := []struct{ tmpl, file string; args map[string]string; wants []string }{
		{"tagSearchField", "templates/partials/tag_search.html", map[string]string{
			"Bare": "1", "OuterClass": "__QBOCLS__", "DataExpr": "__QBCFG__",
			"OnPicked": "__QBPICK__", "Placeholder": "__QBPH__", "OnInput": "render",
			"InputClass": "__QBCLS__", "DataPath": "__QBDP__", "DataField": "__QBDF__", "KeyPrefix": "",
		}, []string{
			`class="__QBOCLS__"`,
			`x-data="tagSearch({ __QBCFG__ })"`,
			`@tag-selected="__QBPICK__"`,
			`placeholder="__QBPH__"`,
			`class="__QBCLS__"`,
			`data-path="__QBDP__"`,
			`data-field="__QBDF__"`,
			`:key="'' + t.id"`,
		}},
		{"selectMenuField", "templates/partials/select_menu.html", map[string]string{
			"DataExpr": "__QBCFG__", "Class": "__QBCLS__", "KeyExpr": "o.value",
			"DataPath": "__QBDP__", "DataField": "__QBDF__",
		}, []string{
			`class="select-menu __QBCLS__"`,
			`x-data="selectMenu({ __QBCFG__ })"`,
			`data-path="__QBDP__"`,
			`data-field="__QBDF__"`,
			`:key="o.value"`,
		}},
	}
	for _, c := range cases {
		tmpl, err := template.New("t").Funcs(handlers.FuncMap).ParseFS(templateFS, c.file)
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := tmpl.ExecuteTemplate(&buf, c.tmpl, c.args); err != nil {
			t.Fatalf("%s: %v", c.tmpl, err)
		}
		out := buf.String()
		for _, want := range c.wants {
			if !strings.Contains(out, want) {
				t.Errorf("rendered %s missing %q", c.tmpl, want)
			}
		}
	}
}
