package main

import (
	"regexp"
	"strings"
	"testing"
)

// 响应式卡片堆叠不变量：所有会被 ≤768px 堆叠 CSS 命中的 <td>（以及为保持
// 整文件规则而顺带标注的键值表 td）必须携带 data-label——窄屏卡片内的
// 字段名由 table.css 的 td::before { content: attr(data-label) } 渲染，
// 漏一格手机上就少一行标签。
func TestStackedTableDataLabels(t *testing.T) {
	tdOpen := regexp.MustCompile(`(?s)<td[^>]*>`)

	files := []struct {
		name string
		read func() (string, error)
	}{
		{"templates/category.html", func() (string, error) {
			b, err := templateFS.ReadFile("templates/category.html")
			return string(b), err
		}},
		{"templates/tag.html", func() (string, error) {
			b, err := templateFS.ReadFile("templates/tag.html")
			return string(b), err
		}},
		{"templates/file_groups.html", func() (string, error) {
			b, err := templateFS.ReadFile("templates/file_groups.html")
			return string(b), err
		}},
		{"static/js/pages/review/main.js", func() (string, error) {
			b, err := staticFS.ReadFile("static/js/pages/review/main.js")
			return string(b), err
		}},
	}

	for _, f := range files {
		src, err := f.read()
		if err != nil {
			t.Fatalf("%s: %v", f.name, err)
		}
		for _, td := range tdOpen.FindAllString(src, -1) {
			if !strings.Contains(td, "data-label") {
				t.Errorf("%s: <td> missing data-label: %.80q", f.name, td)
			}
		}
	}
}

// 堆叠 CSS 的作用域是 .table-wrap table——可堆叠的表一旦丢了包裹容器，
// 窄屏上仍是挤压的桌面表，data-label 全部空转。详情页走工作台布局、
// 不含表格，因此不列入。
func TestStackedTablesWrappedInTableWrap(t *testing.T) {
	for _, name := range []string{
		"templates/category.html",
		"templates/tag.html",
		"templates/file_groups.html",
	} {
		b, err := templateFS.ReadFile(name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !strings.Contains(string(b), `class="table-wrap"`) {
			t.Errorf("%s: stacked table not inside a .table-wrap container", name)
		}
	}
}
