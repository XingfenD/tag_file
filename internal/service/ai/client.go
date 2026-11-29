package ai

import (
	"strings"
)

// visionBodySnippet is how many leading characters of a failed response are kept
// in the user facing error, enough to show the service's own explanation
// ("model not found", "request body too large") without pasting a whole page
// into it.
const visionBodySnippet = 200

// bodySnippet is the leading characters of a response body as it goes into an
// error message, cut on a rune boundary so a Chinese message from the vision
// service cannot end in half a character.
func bodySnippet(body []byte) string {
	text := strings.TrimSpace(string(body))
	runes := []rune(text)
	if len(runes) <= visionBodySnippet {
		return text
	}
	return string(runes[:visionBodySnippet]) + "…"
}
