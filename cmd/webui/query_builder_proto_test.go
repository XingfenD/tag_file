package main

import (
	"bytes"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// findElement returns the first node carrying that id.
func findElement(n *html.Node, id string) *html.Node {
	if n.Type == html.ElementNode {
		for _, a := range n.Attr {
			if a.Key == "id" && a.Val == id {
				return n
			}
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if found := findElement(c, id); found != nil {
			return found
		}
	}
	return nil
}

// The query builder's row skeletons are rendered once by the templates and
// cloned by search/main.js. The clone contract is the pair of template ids plus
// the placeholder tokens the script replaces; a drift here leaves the builder
// with empty rows.
func TestSearchPageRendersQueryBuilderPrototypes(t *testing.T) {
	doc := parseHTML(t, "search", renderPageContent(t, "search"))

	cases := []struct {
		id     string
		tokens []string
	}{
		{"qb-proto-tagsearch", []string{"__PATH__", "__FIELD__", "__INPUT_CLASS__", "__PLACEHOLDER__", "qb-tagwrap"}},
		{"qb-proto-selectmenu", []string{"__PATH__", "__FIELD__", "__CFG_EXPR__", "__WIDTH_CLASS__", "selectMenu({ __CFG_EXPR__ })"}},
	}
	for _, tc := range cases {
		tpl := findElement(doc, tc.id)
		if tpl == nil {
			t.Errorf("search.html has no <template id=%q>", tc.id)
			continue
		}
		if tpl.Data != "template" {
			t.Errorf("#%s is <%s>, want a <template>", tc.id, tpl.Data)
		}
		var buf bytes.Buffer
		if err := html.Render(&buf, tpl); err != nil {
			t.Fatalf("render #%s: %v", tc.id, err)
		}
		out := buf.String()
		for _, token := range tc.tokens {
			if !strings.Contains(out, token) {
				t.Errorf("#%s is missing %q: %s", tc.id, token, out)
			}
		}
	}
}
