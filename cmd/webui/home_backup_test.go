package main

import (
	"testing"

	"golang.org/x/net/html"
)

// 数据导出属于日常维护动作，挂在首页并留在页面目录里；配置页只留配置项。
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

func TestConfigNoLongerHostsDatabaseExport(t *testing.T) {
	doc := parseHTML(t, "config", renderPageContent(t, "config"))

	if link := findAnchorByHref(doc, "/api/export"); link != nil {
		t.Error("配置页仍保留数据导出链接")
	}
	if card := findElementByID(doc, "config-card-export"); card != nil {
		t.Error("配置页仍保留数据导出卡片")
	}
	if nav := findAnchorByAttr(doc, "@click.prevent", "jumpTo('config-card-export')"); nav != nil {
		t.Error("配置页仍保留数据导出目录项")
	}
}

func findAnchorByHref(root *html.Node, href string) *html.Node {
	return findAnchorWith(root, "href", href)
}

func findAnchorByTarget(root *html.Node, target string) *html.Node {
	return findAnchorWith(root, "data-target", target)
}

func findAnchorByAttr(root *html.Node, key, value string) *html.Node {
	return findAnchorWith(root, key, value)
}

func findAnchorWith(root *html.Node, key, value string) *html.Node {
	var found *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if found != nil {
			return
		}
		if n.Type == html.ElementNode && n.Data == "a" {
			for _, a := range n.Attr {
				if a.Key == key && a.Val == value {
					found = n
					return
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return found
}
