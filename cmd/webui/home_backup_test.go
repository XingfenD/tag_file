package main

import (
	"testing"
)

// 数据导出挂载在首页并出现在页面目录中。
func TestHomeHostsDatabaseExport(t *testing.T) {
	doc := parseHTML(t, "home", renderPageContent(t, "home"))

	section := findElementByID(doc, "home-backup")
	if section == nil {
		t.Fatal("首页缺少 #home-backup 卡片")
	}
	if link := findAnchorByHref(section, "/api/export"); link == nil {
		t.Error("#home-backup 内缺少指向 /api/export 的链接")
	}
	if nav := findAnchorByTarget(doc, "home-backup"); nav == nil {
		t.Error("页面目录缺少 home-backup 条目")
	}
}
