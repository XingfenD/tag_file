package handlers

// PageDef is one WebUI page: the template that renders it, the route that
// serves it, and how the sidebar shows it.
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
	// NavHint is the command palette's one-line description.
	NavHint string
	// ShowInNav is false for pages reached from another page (detail views).
	ShowInNav bool
	// Data carries extra template data merged into the render (e.g. recommend
	// mode on the detail page).
	Data map[string]any
}

// Pages is the single registry of WebUI pages. Adding a page means adding one
// entry here plus its template.
var Pages = []PageDef{
	{Name: "home", Route: "/", Active: "home", NavLabel: "首页", NavIcon: "home", NavHint: "控制台", ShowInNav: true},
	{Name: "category", Route: "/categories", Active: "categories", NavLabel: "分类管理", NavIcon: "layers", NavHint: "分类项", ShowInNav: true},
	{Name: "tag", Route: "/tags", Active: "tags", NavLabel: "标签管理", NavIcon: "tag", NavHint: "分类与标签", ShowInNav: true},
	{Name: "file", Route: "/files", Active: "files", NavLabel: "文件管理", NavIcon: "file", NavHint: "目录树 / 扫描 / 导入", ShowInNav: true},
	{Name: "review", Route: "/review", Active: "review", NavLabel: "AI打标", NavIcon: "sparkles", NavHint: "识别任务与待审建议", ShowInNav: true},
	{Name: "search", Route: "/search", Active: "search", NavLabel: "标签搜索", NavIcon: "search", NavHint: "按条件找文件", ShowInNav: true},
	{Name: "config", Route: "/config", Active: "config", NavLabel: "系统配置", NavIcon: "settings", NavHint: "扫描 / AI / 导出", ShowInNav: true},
	{Name: "file_detail", Route: "/files/detail/*path", Active: "files"},
	{Name: "file_groups", Route: "/files/groups/*path", Active: "files"},
	// Recommend renders the detail page drawing files at random instead of
	// taking the path from the URL.
	{Name: "file_detail", Route: "/files/recommend", Active: "recommend", Data: map[string]any{"Recommend": true}},
}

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
