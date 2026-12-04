package main

import (
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// The query builder's row skeletons are rendered once by the templates and
// cloned by search/main.js. The clone contract is the pair of template ids plus
// the placeholder tokens the script replaces; both live in attributes of the
// parsed prototype, not in serialized markup.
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
		tpl := findElementByID(doc, tc.id)
		if tpl == nil {
			t.Errorf("search.html has no <template id=%q>", tc.id)
			continue
		}
		if tpl.Data != "template" {
			t.Errorf("#%s is <%s>, want a <template>", tc.id, tpl.Data)
		}
		attrs := attributeText(tpl)
		for _, token := range tc.tokens {
			if !strings.Contains(attrs, token) {
				t.Errorf("#%s is missing %q in its attributes:\n%s", tc.id, token, attrs)
			}
		}
	}
}

// attributeText joins every attribute value inside one prototype; the tokens
// are replacement targets carried in those values.
func attributeText(node *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		for _, attr := range n.Attr {
			b.WriteString(attr.Val)
			b.WriteByte('\n')
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(node)
	return b.String()
}
