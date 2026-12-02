package main

import (
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// 首页统计卡均为可跳转链接，包含核心页面入口且展示完成度百分比。
func TestHomeOverviewCardsAreEntryPoints(t *testing.T) {
	doc := parseHTML(t, "home", renderPageContent(t, "home"))

	overview := findElementByID(doc, "home-overview")
	if overview == nil {
		t.Fatal("首页缺少 #home-overview 区块")
	}

	cards := findElementsByClass(overview, "stat-card")
	if len(cards) == 0 {
		t.Fatal("首页未渲染任何统计卡")
	}
	hrefs := map[string]bool{}
	for _, card := range cards {
		if card.Data != "a" {
			t.Errorf("统计卡元素是 <%s>，want <a>", card.Data)
		}
		href := attrValue(card, "href")
		if href == "" {
			t.Error("统计卡缺少 href")
			continue
		}
		hrefs[href] = true
	}
	for _, core := range []string{"/files", "/review#ai-sug-card", "/categories", "/tags", "/config"} {
		if !hrefs[core] {
			t.Errorf("统计卡缺少核心入口 %s", core)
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
