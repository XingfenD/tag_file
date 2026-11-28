package main

import (
	"io/fs"
	"strings"
	"testing"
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
