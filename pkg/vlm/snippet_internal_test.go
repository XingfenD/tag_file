package vlm

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// Snippet is what every provider error quotes from a failed response, so its
// two properties are pinned here: rune-safe truncation and trimming.
func TestSnippet(t *testing.T) {
	got := Snippet([]byte(strings.Repeat("模", bodySnippetRunes+50)))
	runes := []rune(got)
	if len(runes) != bodySnippetRunes+1 {
		t.Fatalf("Snippet = %d runes, want %d (200 + 省略号)", len(runes), bodySnippetRunes+1)
	}
	if !utf8.ValidString(got) {
		t.Fatal("Snippet 不是合法 UTF-8: 切在了字节中间")
	}
	if !strings.HasSuffix(got, "…") {
		t.Errorf("Snippet 应以 … 结尾, got %q", got)
	}

	if got := Snippet([]byte("  hi  ")); got != "hi" {
		t.Errorf("Snippet 短 body = %q, want trimmed %q", got, "hi")
	}
}
