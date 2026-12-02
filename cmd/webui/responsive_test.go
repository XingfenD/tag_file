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
// files, so the assertions below run against markup the browser would receive
// rather than against the template source.
func renderPageContent(t *testing.T, page string) string {
	t.Helper()
	tmpl, err := template.New("page").Funcs(handlers.FuncMap).ParseFS(templateFS,
		"templates/"+page+".html", "templates/partials/*.html")
	if err != nil {
		t.Fatalf("parse %s: %v", page, err)
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "content", map[string]any{"Active": page}); err != nil {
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

func nodeClass(n *html.Node) string {
	for _, a := range n.Attr {
		if a.Key == "class" {
			return a.Val
		}
	}
	return ""
}

func hasClass(n *html.Node, class string) bool {
	for _, c := range strings.Fields(nodeClass(n)) {
		if c == class {
			return true
		}
	}
	return false
}

// 响应式卡片堆叠不变量：渲染后的每个 <td> 必须携带非空 data-label——窄屏
// 卡片内的字段名由 table.css 的 td::before { content: attr(data-label) } 渲染，
// 漏一格手机上就少一行标签。
func TestStackedTableDataLabels(t *testing.T) {
	for _, page := range []string{"category", "tag", "file_groups", "review"} {
		out := renderPageContent(t, page)
		tds := 0
		var walk func(*html.Node)
		walk = func(n *html.Node) {
			if n.Type == html.ElementNode && n.Data == "td" {
				tds++
				label := ""
				for _, a := range n.Attr {
					if a.Key == "data-label" {
						label = strings.TrimSpace(a.Val)
					}
				}
				if label == "" {
					t.Errorf("%s: rendered <td> missing data-label", page)
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
		}
		walk(parseHTML(t, page, out))
		if tds == 0 {
			t.Errorf("%s: rendered output has no <td> — the check would pass vacuously", page)
		}
	}
}

// 堆叠 CSS 的作用域是 .table-wrap table——可堆叠的表一旦丢了包裹容器，
// 窄屏上仍是挤压的桌面表，data-label 全部空转。详情页走工作台布局、
// 不含表格，因此不列入。
func TestStackedTablesWrappedInTableWrap(t *testing.T) {
	for _, page := range []string{"category", "tag", "file_groups", "review"} {
		tables := 0
		var walk func(*html.Node, bool)
		walk = func(n *html.Node, inWrap bool) {
			if n.Type == html.ElementNode {
				switch n.Data {
				case "div":
					if hasClass(n, "table-wrap") {
						inWrap = true
					}
				case "table":
					tables++
					if !inWrap {
						t.Errorf("%s: rendered <table> is not inside .table-wrap", page)
					}
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c, inWrap)
			}
		}
		walk(parseHTML(t, page, renderPageContent(t, page)), false)
		if tables == 0 {
			t.Errorf("%s: rendered output has no <table> — the check would pass vacuously", page)
		}
	}
}

// 详情页两条结构性不变量：
//   - 推荐流水线必须 x-if 挂载：x-show 只隐藏，内部绑定仍在每轮求值；
//   - 视频节点不绑 @click：放大入口只在图片上，视频保留原生控件点击。
func TestFileDetailStructure(t *testing.T) {
	out := renderPageContent(t, "file_detail")
	doc := parseHTML(t, "file_detail", out)

	hasRecommendIf := false
	videos := 0
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			for _, a := range n.Attr {
				switch {
				// 只认以 recommend 开头的表达式；"loading || (recommend && …)" 这类复合条件不算推荐区块。
				case a.Key == "x-show" && strings.HasPrefix(a.Val, "recommend"):
					t.Errorf("file_detail: recommend blocks use x-show (must be x-if: x-show keeps inner bindings evaluating)")
				case a.Key == "x-if" && a.Val == "recommend":
					hasRecommendIf = true
				}
			}
			if n.Data == "video" && hasClass(n, "stage-media") {
				videos++
				for _, a := range n.Attr {
					if a.Key == "@click" {
						t.Errorf("file_detail: <video class=\"stage-media\"> binds @click — click-to-zoom is image-only")
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	if !hasRecommendIf {
		t.Error("file_detail: no x-if attribute mentioning recommend was found")
	}
	if videos == 0 {
		t.Error("file_detail: rendered output has no <video class=\"stage-media\"> — the check would pass vacuously")
	}
}

// 页面目录的每个锚点都必须落在同一份渲染结果里的 id 上，否则点一下只是
// 改地址栏。页面清单在此维护，新增目录页时补进来。
func TestSectionRailTargetsExist(t *testing.T) {
	for _, page := range []string{"home", "category", "review", "search", "file_groups"} {
		out := renderPageContent(t, page)
		doc := parseHTML(t, page, out)

		rails := 0
		var targets []string
		ids := map[string]bool{}
		var walk func(*html.Node, bool)
		walk = func(n *html.Node, inLayout bool) {
			if n.Type == html.ElementNode {
				inLayout = inLayout || hasClass(n, "page-layout")
				if n.Data == "aside" && hasClass(n, "section-nav") {
					rails++
					if !inLayout {
						t.Errorf("%s: section rail is outside .page-layout", page)
					}
				}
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
				walk(c, inLayout)
			}
		}
		walk(doc, false)

		if rails != 1 {
			t.Errorf("%s: section rail count = %d, want 1", page, rails)
		}
		if len(targets) < 2 {
			t.Errorf("%s: section rail has %d links, want at least 2", page, len(targets))
		}
		for _, id := range targets {
			if !ids[id] {
				t.Errorf("%s: section link targets #%s, which the page does not render", page, id)
			}
		}
	}
}

// 工作台的标题不在整页顶部，而是左栏第一格；右侧面板从第一行就铺满。
func TestWorkbenchRailHeader(t *testing.T) {
	for _, page := range []string{"tag", "file_detail"} {
		doc := parseHTML(t, page, renderPageContent(t, page))
		var layout *html.Node
		var walk func(*html.Node)
		walk = func(n *html.Node) {
			if n.Type == html.ElementNode && hasClass(n, "workbench-layout") {
				layout = n
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
		}
		walk(doc)
		if layout == nil {
			t.Fatalf("%s: no .workbench-layout", page)
		}
		header, main := false, false
		var scan func(*html.Node)
		scan = func(n *html.Node) {
			if n.Type == html.ElementNode {
				if hasClass(n, "page-header") && hasClass(n, "page-header--rail") {
					header = true
				}
				if hasClass(n, "split-main") || hasClass(n, "detail-main") {
					main = true
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				scan(c)
			}
		}
		for c := layout.FirstChild; c != nil; c = c.NextSibling {
			scan(c)
		}
		if !header || !main {
			t.Errorf("%s: rail header=%v main=%v, want both inside the layout", page, header, main)
		}
	}
}

// 扫描与导入归首页：卡片、两个表单、可键盘操作的折叠头和目录顺序。
func TestHomeOwnsScanImport(t *testing.T) {
	doc := parseHTML(t, "home", renderPageContent(t, "home"))
	var card *html.Node
	var targets []string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			for _, a := range n.Attr {
				if a.Key == "id" && a.Val == "home-scan" {
					card = n
				}
				if a.Key == "data-target" && n.Data == "a" {
					targets = append(targets, a.Val)
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)

	if card == nil || !hasClass(card, "config-group") {
		t.Fatal("home: #home-scan is missing or not a config-group card")
	}

	ids := map[string]*html.Node{}
	var head *html.Node
	var scan func(*html.Node)
	scan = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if hasClass(n, "config-group-head") {
				head = n
			}
			for _, a := range n.Attr {
				if a.Key == "id" {
					ids[a.Val] = n
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			scan(c)
		}
	}
	scan(card)

	for _, id := range []string{"scan-form", "import-form", "home-scan-body"} {
		if ids[id] == nil {
			t.Errorf("home: #%s is not inside #home-scan", id)
		}
	}
	assertCollapseHead(t, "home", head, "home-scan-body")

	if got := strings.Join(targets, ","); got != "home-overview,home-workflows,home-scan,home-backup" {
		t.Errorf("home: rail order = %s", got)
	}
}

// assertCollapseHead 校验折叠卡片的标题行契约：整行可点、可聚焦，键盘与
// 点击等价，aria-controls 指向卡片体。
func assertCollapseHead(t *testing.T, page string, head *html.Node, bodyID string) {
	t.Helper()
	if head == nil {
		t.Fatalf("%s: collapse head missing", page)
	}
	attrs := map[string]string{}
	for _, a := range head.Attr {
		attrs[a.Key] = a.Val
	}
	for key, want := range map[string]string{
		"role":                   "button",
		"tabindex":               "0",
		"aria-controls":          bodyID,
		":aria-expanded":         "!collapsed",
		"@keydown.enter.prevent": "toggle()",
		"@keydown.space.prevent": "toggle()",
	} {
		if attrs[key] != want {
			t.Errorf("%s: collapse head %s = %q, want %q", page, key, attrs[key], want)
		}
	}
}

// findElementByID walks a parsed subtree for the element with the given id.
func findElementByID(root *html.Node, id string) *html.Node {
	var found *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if found != nil {
			return
		}
		if n.Type == html.ElementNode {
			for _, a := range n.Attr {
				if a.Key == "id" && a.Val == id {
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

func findElementByClass(root *html.Node, class string) *html.Node {
	var found *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if found != nil {
			return
		}
		if n.Type == html.ElementNode && hasClass(n, class) {
			found = n
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return found
}

// 发起识别与首页扫描导入共用同一张折叠卡片：标题行切换收起/展开，
// 表单留在卡片体内。
func TestReviewEnqueueCardIsCollapsible(t *testing.T) {
	doc := parseHTML(t, "review", renderPageContent(t, "review"))
	card := findElementByID(doc, "ai-enqueue-card")
	if card == nil || !hasClass(card, "config-group") {
		t.Fatal("review: #ai-enqueue-card is missing or not a config-group card")
	}
	for _, id := range []string{"ai-enqueue-body", "ai-enqueue-form"} {
		if findElementByID(card, id) == nil {
			t.Errorf("review: #%s is not inside #ai-enqueue-card", id)
		}
	}
	assertCollapseHead(t, "review", findElementByClass(card, "config-group-head"), "ai-enqueue-body")
}

// 待审页的任务表与建议分组使用 Alpine keyed x-for 声明式渲染，保证勾选过渡动画
// 与缩略图节点复用，且文件级全选框绑定半选态与无障碍名称。
func TestReviewTablesAreDeclarative(t *testing.T) {
	doc := parseHTML(t, "review", renderPageContent(t, "review"))

	for _, id := range []string{"ai-task-tbody", "ai-sug-groups"} {
		el := findElementByID(doc, id)
		if el == nil {
			t.Fatalf("review: #%s missing", id)
		}
		for _, a := range el.Attr {
			if a.Key == "x-html" {
				t.Errorf("review: #%s must not use x-html (use keyed x-for to preserve DOM nodes and check animations)", id)
			}
		}
	}

	keys := map[string]bool{}
	hasGroupIndeterminate := false
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if n.Data == "template" {
				var xfor, key string
				for _, a := range n.Attr {
					if a.Key == "x-for" {
						xfor = a.Val
					}
					if a.Key == ":key" {
						key = a.Val
					}
				}
				if xfor != "" && key != "" {
					keys[key] = true
				}
			}
			if n.Data == "input" {
				var effect, aria string
				for _, a := range n.Attr {
					if a.Key == "x-effect" {
						effect = a.Val
					}
					if a.Key == "aria-label" {
						aria = a.Val
					}
				}
				if strings.Contains(effect, "indeterminate") && aria != "" {
					hasGroupIndeterminate = true
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)

	for _, want := range []string{"t.task_id", "g.file_id", "s.suggestion_id"} {
		if !keys[want] {
			t.Errorf("review: missing keyed x-for with :key=%q", want)
		}
	}
	if !hasGroupIndeterminate {
		t.Error("review: group select-all checkbox missing aria-label or x-effect indeterminate binding")
	}
}

// 文件页只留文件列表：扫描/导入已归首页，单项目的目录也不再保留。
func TestFilePageHasNoScanOrRail(t *testing.T) {
	doc := parseHTML(t, "file", renderPageContent(t, "file"))
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if hasClass(n, "section-nav") {
				t.Error("file: single-section page must not render a section rail")
			}
			for _, a := range n.Attr {
				if a.Key == "id" && (a.Val == "scan-form" || a.Val == "import-form") {
					t.Errorf("file: %s moved to the home page", a.Val)
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
}

// Alpine 表达式只有在 x-data 作用域内才求值：页头链接若落在作用域外，
// detailLink() 得到 undefined，链接静默失效。
func TestFileGroupsBackLinkInsideAlpineScope(t *testing.T) {
	doc := parseHTML(t, "file_groups", renderPageContent(t, "file_groups"))

	var link *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			for _, a := range n.Attr {
				if a.Key == ":href" && strings.Contains(a.Val, "detailLink()") {
					link = n
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	if link == nil {
		t.Fatal("file_groups: no back link bound to detailLink()")
	}

	for p := link.Parent; p != nil; p = p.Parent {
		for _, a := range p.Attr {
			if a.Key == "x-data" && strings.Contains(a.Val, "fileGroupsPage") {
				return
			}
		}
	}
	t.Fatal("file_groups: detailLink() back link is outside the fileGroupsPage scope")
}
