package handlers

// PageDef is one WebUI page: the template that renders it and the route that
// serves it. Navigation labels, icons, and active state live in the frontend
// core/routes.js; templates render with no backend data.
type PageDef struct {
	// Name is the template base name: templates/<Name>.html.
	Name string
	// Route is the gin path; "*path" and ":id" are allowed.
	Route string
}

// Pages is the single registry of WebUI pages. Adding a page means adding one
// entry here plus its template.
var Pages = []PageDef{
	{Name: "home", Route: "/"},
	{Name: "category", Route: "/categories"},
	{Name: "tag", Route: "/tags"},
	{Name: "file", Route: "/files"},
	{Name: "review", Route: "/review"},
	{Name: "search", Route: "/search"},
	{Name: "config", Route: "/config"},
	{Name: "file_detail", Route: "/files/detail/*path"},
	{Name: "file_groups", Route: "/files/groups/*path"},
	// Recommend reuses the detail template, drawing files at random; the
	// frontend tells the mode from the path.
	{Name: "file_detail", Route: "/files/recommend"},
}
