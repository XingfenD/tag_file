package handlers

// PageDef is one WebUI page: the template that renders it, the route that
// serves it, and how the sidebar shows it. Everything that used to be listed in
// main.go, RegisterRoutes and base.html lives here.
type PageDef struct {
	// Name is the template base name: templates/<Name>.html.
	Name string
	// Route is the gin path; "*path" and ":id" are allowed.
	Route string
	// Active is the sidebar key this page highlights.
	Active string
	// NavLabel and NavIcon describe the sidebar entry (empty when ShowInNav is
	// false).
	NavLabel string
	NavIcon  string
	// ShowInNav is false for pages reached from another page (detail views).
	ShowInNav bool
}

// Pages is the single registry of WebUI pages. Adding a page means adding one
// entry here plus its template.
var Pages = []PageDef{
	{Name: "home", Route: "/", Active: "home", NavLabel: "首页", NavIcon: "home", ShowInNav: true},
	{Name: "category", Route: "/categories", Active: "categories", NavLabel: "分类管理", NavIcon: "layers", ShowInNav: true},
	{Name: "tag", Route: "/tags", Active: "tags", NavLabel: "标签管理", NavIcon: "tag", ShowInNav: true},
	{Name: "schema", Route: "/schemas", Active: "schemas", NavLabel: "场景管理", NavIcon: "shapes", ShowInNav: true},
	{Name: "file", Route: "/files", Active: "files", NavLabel: "文件管理", NavIcon: "file", ShowInNav: true},
	{Name: "review", Route: "/review", Active: "review", NavLabel: "待审队列", NavIcon: "clipboard-check", ShowInNav: true},
	{Name: "search", Route: "/search", Active: "search", NavLabel: "标签搜索", NavIcon: "search", ShowInNav: true},
	{Name: "config", Route: "/config", Active: "config", NavLabel: "系统配置", NavIcon: "settings", ShowInNav: true},
	{Name: "file_detail", Route: "/files/detail/*path", Active: "files"},
	{Name: "file_groups", Route: "/files/groups/*path", Active: "files"},
}

// RecommendRoute renders the detail page in recommend mode, where the file to
// tag is drawn at random instead of taken from the URL.
const RecommendRoute = "/files/recommend"

// Nav returns the pages the sidebar lists, in registry order.
func Nav() []PageDef {
	nav := make([]PageDef, 0, len(Pages))
	for _, p := range Pages {
		if p.ShowInNav {
			nav = append(nav, p)
		}
	}
	return nav
}
