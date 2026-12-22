package main

import (
	"bytes"
	"html/template"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/cmd/webui/handlers"
	"golang.org/x/net/html"
)

// renderPageContent renders one page's content block from the real template
// files, so assertions run against markup the browser would receive rather
// than against the template source.
func renderPageContent(t *testing.T, page string) string {
	t.Helper()
	tmpl, err := template.New("page").Funcs(handlers.FuncMap).ParseFS(templateFS,
		"templates/"+page+".html", "templates/partials/*.html")
	if err != nil {
		t.Fatalf("parse %s: %v", page, err)
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "content", nil); err != nil {
		t.Fatalf("render %s: %v", page, err)
	}
	return buf.String()
}

func parseHTML(t *testing.T, page, out string) *html.Node {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(out))
	if err != nil {
		t.Fatalf("%s: parse rendered HTML: %v", page, err)
	}
	return doc
}

// renderFullPage renders base + page with zero data, matching handlers.Render.
func renderFullPage(t *testing.T, page string) *html.Node {
	t.Helper()
	base, err := template.New("base").Funcs(handlers.FuncMap).ParseFS(templateFS, "templates/base.html")
	if err != nil {
		t.Fatalf("parse base: %v", err)
	}
	clone, err := base.Clone()
	if err != nil {
		t.Fatalf("clone base for %s: %v", page, err)
	}
	tmpl, err := clone.ParseFS(templateFS, append([]string{"templates/" + page + ".html"}, partialTemplates...)...)
	if err != nil {
		t.Fatalf("parse %s: %v", page, err)
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "base", struct{}{}); err != nil {
		t.Fatalf("render %s: %v", page, err)
	}
	return parseHTML(t, page, buf.String())
}

// 页面目录页由注册表驱动：任何渲染出 section rail 链接的页面，其每个
// data-target 都必须命中同一份渲染结果里的 id，否则点击只是改地址栏。
func TestSectionRailTargetsExist(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range handlers.Pages {
		if seen[p.Name] {
			continue
		}
		seen[p.Name] = true
		doc := parseHTML(t, p.Name, renderPageContent(t, p.Name))

		var targets []string
		ids := map[string]bool{}
		var walk func(*html.Node)
		walk = func(n *html.Node) {
			if n.Type == html.ElementNode {
				for _, a := range n.Attr {
					switch {
					case a.Key == "id":
						ids[a.Val] = true
					case a.Key == "data-target" && n.Data == "a":
						targets = append(targets, a.Val)
					}
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
		}
		walk(doc)
		for _, id := range targets {
			if !ids[id] {
				t.Errorf("%s: section link targets #%s, which the page does not render", p.Name, id)
			}
		}
	}
}

// Every static <use href="#i-x"> rendered by a page must exist in its sprite.
func TestTemplateIconsExistInSprite(t *testing.T) {
	seen := map[string]bool{}
	checked := 0
	for _, p := range handlers.Pages {
		if seen[p.Name] {
			continue
		}
		seen[p.Name] = true
		doc := renderFullPage(t, p.Name)

		defined := map[string]bool{}
		var refs []string
		var walk func(*html.Node)
		walk = func(n *html.Node) {
			if n.Type == html.ElementNode {
				switch n.Data {
				case "symbol":
					if id, ok := nodeAttr(n, "id"); ok && strings.HasPrefix(id, "i-") {
						defined[strings.TrimPrefix(id, "i-")] = true
					}
				case "use":
					if href, ok := nodeAttr(n, "href"); ok && strings.HasPrefix(href, "#i-") {
						refs = append(refs, strings.TrimPrefix(href, "#i-"))
					}
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
		}
		walk(doc)
		if len(defined) == 0 {
			t.Fatalf("%s: sprite defines no icons", p.Name)
		}
		for _, name := range refs {
			checked++
			if !defined[name] {
				t.Errorf("%s: references missing sprite icon i-%s", p.Name, name)
			}
		}
	}
	if checked == 0 {
		t.Error("no static icon references rendered; check would pass vacuously")
	}
}

func nodeAttr(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val, true
		}
	}
	return "", false
}

// boundAttr reports a static attribute or its Alpine :attr / x-bind:attr binding.
func boundAttr(n *html.Node, key string) (val string, dynamic, ok bool) {
	for _, a := range n.Attr {
		switch a.Key {
		case key:
			return a.Val, false, true
		case ":" + key, "x-bind:" + key:
			return a.Val, true, true
		}
	}
	return "", false, false
}

func firstElement(root *html.Node, match func(*html.Node) bool) *html.Node {
	var found *html.Node
	var walk func(*html.Node)
	walk = func(cur *html.Node) {
		if found != nil {
			return
		}
		if cur.Type == html.ElementNode && match(cur) {
			found = cur
			return
		}
		for c := cur.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return found
}

// skeleton partial 承载 rows / cards / stage 三种形态及无障碍契约（role=status + aria-busy=true）。
func TestSkeletonPartialVariants(t *testing.T) {
	tmpl, err := template.New("skel").Funcs(handlers.FuncMap).ParseFS(templateFS, "templates/partials/skeleton.html")
	if err != nil {
		t.Fatalf("parse skeleton partial: %v", err)
	}
	render := func(data map[string]any) *html.Node {
		t.Helper()
		var buf bytes.Buffer
		if err := tmpl.ExecuteTemplate(&buf, "skeleton", data); err != nil {
			t.Fatalf("execute skeleton(%v): %v", data, err)
		}
		return parseHTML(t, "skeleton", buf.String())
	}
	statusRoot := func(variant string, doc *html.Node) *html.Node {
		t.Helper()
		root := firstElement(doc, func(n *html.Node) bool {
			role, _ := nodeAttr(n, "role")
			return role == "status"
		})
		if root == nil {
			t.Fatalf("%s variant did not render a role=status root", variant)
		}
		if busy, _ := nodeAttr(root, "aria-busy"); busy != "true" {
			t.Errorf("%s aria-busy = %q, want true", variant, busy)
		}
		return root
	}

	rowsDoc := render(map[string]any{"Variant": "rows", "Count": 4, "Compact": true, "Show": "loading", "Id": "s-rows"})
	rowsRoot := statusRoot("rows", rowsDoc)
	if id, _ := nodeAttr(rowsRoot, "id"); id != "s-rows" {
		t.Errorf("rows id = %q, want s-rows", id)
	}

	cardsDoc := render(map[string]any{"Variant": "cards", "Count": 3, "Class": "skel-cards--stack"})
	statusRoot("cards", cardsDoc)

	stageDoc := render(map[string]any{"Variant": "stage", "Show": "loading && !detail"})
	statusRoot("stage", stageDoc)
}

// autocomplete partial 的 label 关联、listbox 名称与 combobox/listbox/option ARIA 必须成对存在。
func TestAutocompletePartialAccessibility(t *testing.T) {
	tmpl, err := template.New("ac").Funcs(handlers.FuncMap).ParseFS(templateFS,
		"templates/partials/autocomplete.html", "templates/partials/skeleton.html")
	if err != nil {
		t.Fatalf("parse autocomplete partials: %v", err)
	}
	findByRole := func(doc *html.Node, role string) *html.Node {
		return firstElement(doc, func(n *html.Node) bool {
			r, _ := nodeAttr(n, "role")
			return r == role
		})
	}

	cases := []struct {
		name           string
		data           map[string]any
		listLabel      string
		wantLabel      bool
		labelText      string
		inputID        string
		inputAriaLabel string
	}{
		{
			name:      "label without input id binds dynamically",
			data:      map[string]any{"Model": "value", "Label": "目录"},
			listLabel: "目录",
			wantLabel: true,
			labelText: "目录",
		},
		{
			name:      "label associates with static input id",
			data:      map[string]any{"Model": "dir", "Label": "目录", "InputId": "dir-input"},
			listLabel: "目录",
			wantLabel: true,
			labelText: "目录",
			inputID:   "dir-input",
		},
		{
			name:           "aria-label names label-less combobox and listbox",
			data:           map[string]any{"Model": "scanDir", "AriaLabel": "扫描目录"},
			listLabel:      "扫描目录",
			wantLabel:      false,
			inputAriaLabel: "扫描目录",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := tmpl.ExecuteTemplate(&buf, "autocompleteField", tc.data); err != nil {
				t.Fatalf("execute autocompleteField(%v): %v", tc.data, err)
			}
			doc := parseHTML(t, "autocomplete", buf.String())
			input := findByRole(doc, "combobox")
			list := findByRole(doc, "listbox")
			if input == nil || list == nil {
				t.Fatalf("combobox=%v listbox=%v, want both", input != nil, list != nil)
			}
			if got, _ := nodeAttr(input, "aria-autocomplete"); got != "list" {
				t.Errorf("aria-autocomplete = %q, want list", got)
			}
			if got, _ := nodeAttr(input, "aria-haspopup"); got != "listbox" {
				t.Errorf("aria-haspopup = %q, want listbox", got)
			}
			for _, attr := range []string{"aria-expanded", "aria-controls", "aria-activedescendant"} {
				if _, dynamic, ok := boundAttr(input, attr); !ok || !dynamic {
					t.Errorf("combobox missing dynamic %s binding", attr)
				}
			}
			controls, _, controlsOK := boundAttr(input, "aria-controls")
			listID, _, listIDOK := boundAttr(list, "id")
			if !controlsOK || !listIDOK || controls != listID {
				t.Errorf("combobox aria-controls = %q (present=%v), listbox id = %q (present=%v), want matching reference",
					controls, controlsOK, listID, listIDOK)
			}
			if got, _ := nodeAttr(list, "aria-label"); got != tc.listLabel {
				t.Errorf("listbox aria-label = %q, want %q", got, tc.listLabel)
			}
			if findByRole(doc, "option") == nil {
				t.Error("missing role=option template row")
			}

			label := firstElement(doc, func(n *html.Node) bool { return n.Data == "label" })
			if !tc.wantLabel {
				if label != nil {
					t.Error("label rendered without Label parameter")
				}
				if got, _ := nodeAttr(input, "aria-label"); got != tc.inputAriaLabel {
					t.Errorf("input aria-label = %q, want %q", got, tc.inputAriaLabel)
				}
				return
			}
			if label == nil {
				t.Fatal("label not rendered")
			}
			labelFor, _, labelForOK := boundAttr(label, "for")
			inputID, _, inputIDOK := boundAttr(input, "id")
			if !labelForOK || !inputIDOK || labelFor != inputID {
				t.Errorf("label for = %q (present=%v), input id = %q (present=%v), want matching reference",
					labelFor, labelForOK, inputID, inputIDOK)
			}
			if !strings.Contains(labelTextOf(label), tc.labelText) {
				t.Errorf("label text = %q, want %q", labelTextOf(label), tc.labelText)
			}
			if tc.inputID != "" && inputID != tc.inputID {
				t.Errorf("input id = %q, want %q", inputID, tc.inputID)
			}
		})
	}
}

func labelTextOf(label *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(label)
	return strings.TrimSpace(b.String())
}

// 异步列表/详情/配置/搜索页均挂载可被辅助技术识别的加载占位，而非回退到空态文案。
func TestAsyncPagesRenderLoadingPlaceholder(t *testing.T) {
	for _, page := range []string{"file", "file_detail", "tag", "review", "config", "search"} {
		doc := parseHTML(t, page, renderPageContent(t, page))
		placeholders := 0
		var walk func(*html.Node)
		walk = func(n *html.Node) {
			if n.Type == html.ElementNode {
				if role, _ := nodeAttr(n, "role"); role == "status" {
					placeholders++
					if busy, _ := nodeAttr(n, "aria-busy"); busy != "true" {
						t.Errorf("%s: loading placeholder aria-busy = %q, want true", page, busy)
					}
					if _, ok := nodeAttr(n, "x-show"); !ok {
						t.Errorf("%s: loading placeholder lacks x-show visibility binding", page)
					}
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
		}
		walk(doc)
		if placeholders == 0 {
			t.Errorf("%s: renders no loading placeholder", page)
		}
	}
}
