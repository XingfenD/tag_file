package util

import "testing"

func TestTruncate(t *testing.T) {
	cases := []struct {
		name   string
		input  string
		maxLen int
		want   string
	}{
		{"short string unchanged", "abc", 5, "abc"},
		{"exact length unchanged", "abcde", 5, "abcde"},
		{"ascii tail with ellipsis", "abcdefgh", 5, "...gh"},
		{"chinese keeps whole runes", "标签文件管理", 5, "...管理"},
		{"budget of three returns leading runes", "abcdef", 3, "abc"},
		{"budget below three returns leading runes", "标签文件", 2, "标签"},
		{"zero budget returns empty", "abc", 0, ""},
		{"negative budget returns empty", "abc", -1, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Truncate(c.input, c.maxLen); got != c.want {
				t.Errorf("Truncate(%q, %d) = %q, want %q", c.input, c.maxLen, got, c.want)
			}
		})
	}
}
