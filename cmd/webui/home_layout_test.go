package main

import (
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// 首页的动线是「看状态 → 选入口 → 干活」：统计卡直接把人带到对应页面，
// 工作流入口各自指向不同落点，数据备份收成一行。
func TestHomeOverviewCardsAreEntryPoints(t *testing.T) {
	doc := parseHTML(t, "home", renderPageContent(t, "home"))

	overview := findElementByID(doc, "home-overview")
	if overview == nil {
		t.Fatal("首页缺少 #home-overview 区块")
	}

	want := map[string]bool{
		"/files":               false,
		"/review#ai-sug-card":  false,
		"/review#ai-task-card": false,
		"/categories":          false,
		"/tags":                false,
		"/config":              false,
	}
	cards := findElementsByClass(overview, "stat-card")
	if len(cards) != len(want) {
		t.Fatalf("统计卡 = %d 张，want %d", len(cards), len(want))
	}
	for _, card := range cards {
		if card.Data != "a" {
			t.Errorf("统计卡元素是 <%s>，want <a>", card.Data)
		}
		href := attrValue(card, "href")
		if _, ok := want[href]; !ok {
			t.Errorf("统计卡 href = %q，不在预期落点里", href)
			continue
		}
		want[href] = true
	}
	for href, seen := range want {
		if !seen {
			t.Errorf("缺少指向 %s 的统计卡", href)
		}
	}

	if pct := findElementsByClass(overview, "stat-pct"); len(pct) != 1 {
		t.Errorf("完成度百分比读数 = %d 个，want 1", len(pct))
	} else if expr := attrValue(pct[0], "x-text"); !strings.Contains(expr, "completionPct") {
		t.Errorf("百分比读数绑定 = %q，want completionPct", expr)
	}
}

func TestHomeWorkflowsSplitTheirLandingPoints(t *testing.T) {
	doc := parseHTML(t, "home", renderPageContent(t, "home"))

	section := findElementByID(doc, "home-workflows")
	if section == nil {
		t.Fatal("首页缺少 #home-workflows 区块")
	}

	got := map[string]bool{}
	for _, card := range findElementsByClass(section, "workflow-card") {
		got[attrValue(card, "href")] = true
	}
	for _, href := range []string{"#home-scan", "/review#ai-enqueue-card", "/review#ai-sug-card", "/files/recommend"} {
		if !got[href] {
			t.Errorf("常用工作流缺少 href=%s 的入口（现有 %v）", href, got)
		}
	}
}

// 扫描入口是一个锚点 + 展开动作：无 JS 时 href 仍能把人带到卡片，
// 有 Alpine 时 openScan 先发 expand-section 让卡片自己展开。
func TestHomeScanShortcutExpandsItsCard(t *testing.T) {
	doc := parseHTML(t, "home", renderPageContent(t, "home"))

	card := findElementByID(doc, "home-scan")
	if card == nil {
		t.Fatal("首页缺少 #home-scan 卡片")
	}
	if expr := attrValue(card, "@expand-section.window"); !strings.Contains(expr, "expand()") {
		t.Errorf("#home-scan 未监听 expand-section：%q", expr)
	}

	var shortcut *html.Node
	for _, a := range findElementsByClass(doc, "workflow-card") {
		if attrValue(a, "href") == "#home-scan" {
			shortcut = a
		}
	}
	if shortcut == nil {
		t.Fatal("常用工作流缺少「扫描目录」入口")
	}
	if expr := attrValue(shortcut, "@click.prevent"); !strings.Contains(expr, "openScan()") {
		t.Errorf("「扫描目录」点击处理 = %q，want openScan()", expr)
	}
}

func TestHomeBackupIsASlimBar(t *testing.T) {
	doc := parseHTML(t, "home", renderPageContent(t, "home"))

	card := findElementByID(doc, "home-backup")
	if card == nil {
		t.Fatal("首页缺少 #home-backup 卡片")
	}
	if !hasClass(card, "card-slim") {
		t.Error("数据备份卡片未使用 card-slim 紧凑档")
	}
	if link := findAnchorByHref(card, "/api/export"); link == nil {
		t.Error("#home-backup 内缺少指向 /api/export 的链接")
	}
}

func findElementsByClass(root *html.Node, class string) []*html.Node {
	var found []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && hasClass(n, class) {
			found = append(found, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return found
}

func attrValue(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}
