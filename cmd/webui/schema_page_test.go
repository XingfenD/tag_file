package main

import (
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// 场景管理页必须挂在共享的页头 / rail / 卡片骨架上：页头进 .page-header，
// 场景清单进可拖拽的 .panel.dir-sidebar，右侧用 .card-header 承载动作。
func TestSchemaPageLayout(t *testing.T) {
	doc := parseHTML(t, "schema", renderPageContent(t, "schema"))

	// 页头
	header := schemaFind(doc, func(n *html.Node) bool {
		return n.Data == "div" && hasClass(n, "page-header")
	})
	if header == nil {
		t.Fatal("缺少 div.page-header")
	}
	if schemaFind(header, func(n *html.Node) bool {
		return n.Data == "h2" && hasClass(n, "page-title")
	}) == nil {
		t.Error("page-header 内缺少 h2.page-title")
	}

	// 左栏 rail
	rail := schemaFind(doc, func(n *html.Node) bool {
		return n.Data == "aside" && hasClass(n, "panel") && hasClass(n, "dir-sidebar")
	})
	if rail == nil {
		t.Fatal("缺少 aside.panel.dir-sidebar")
	}
	nav := schemaFind(rail, func(n *html.Node) bool {
		return n.Data == "nav" && hasClass(n, "config-nav")
	})
	if nav == nil {
		t.Fatal("rail 内缺少 nav.config-nav")
	}
	item := schemaFind(nav, func(n *html.Node) bool {
		return n.Data == "button" && hasClass(n, "config-nav-item")
	})
	if item == nil {
		t.Fatal("场景条目必须是 button.config-nav-item")
	}
	if got := schemaAttr(item, "type"); got != "button" {
		t.Errorf("场景条目 type = %q, want button", got)
	}

	// 拖拽把手与 rail 同级
	host := rail.Parent
	if host == nil {
		t.Fatal("rail 没有父节点")
	}
	if schemaFind(host, func(n *html.Node) bool {
		return n.Data == "div" && hasClass(n, "dir-resize")
	}) == nil {
		t.Error("rail 同级缺少 div.dir-resize")
	}

	// 右列卡片：动作行在 card-header 的工具条里
	main := schemaFind(host, func(n *html.Node) bool {
		return n.Data == "div" && hasClass(n, "split-main")
	})
	if main == nil {
		t.Fatal("缺少 div.split-main")
	}
	cardTmpl := schemaFind(main, func(n *html.Node) bool {
		return n.Data == "template" && strings.Contains(schemaAttr(n, "x-for"), "visibleSchemas()")
	})
	if cardTmpl == nil {
		t.Fatal("选中场景的卡片必须渲染在 x-for=\"cur in visibleSchemas()\" 的模板里")
	}
	cardHeader := schemaFind(cardTmpl, func(n *html.Node) bool {
		return n.Data == "div" && hasClass(n, "card") && schemaHasDescendant(n, func(d *html.Node) bool {
			return d.Data == "div" && hasClass(d, "card-header")
		})
	})
	if cardHeader == nil {
		t.Fatal("卡片缺少 .card-header")
	}
	toolbar := schemaFind(cardHeader, func(n *html.Node) bool {
		return n.Data == "div" && hasClass(n, "toolbar")
	})
	if toolbar == nil {
		t.Fatal("card-header 内缺少 .toolbar")
	}
	if schemaFind(toolbar, func(n *html.Node) bool {
		return n.Data == "button" && hasClass(n, "btn-primary")
	}) == nil {
		t.Error("工具条内缺少主操作按钮（添加字段）")
	}

	// 用户输入只走 x-text，禁用 x-html
	if bad := schemaFind(doc, func(n *html.Node) bool {
		return schemaAttr(n, "x-html") != ""
	}); bad != nil {
		t.Errorf("<%s> 使用了 x-html，场景名/描述可能被当成 HTML 渲染", bad.Data)
	}
}

func schemaFind(root *html.Node, match func(*html.Node) bool) *html.Node {
	if root.Type == html.ElementNode && match(root) {
		return root
	}
	for c := root.FirstChild; c != nil; c = c.NextSibling {
		if got := schemaFind(c, match); got != nil {
			return got
		}
	}
	return nil
}

func schemaHasDescendant(root *html.Node, match func(*html.Node) bool) bool {
	return schemaFind(root, match) != nil
}

func schemaAttr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}
