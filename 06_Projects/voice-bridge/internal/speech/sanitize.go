// Package speech holds text cleanup shared by the bridge and the Piper worker.
package speech

import (
	"regexp"
	"strings"
)

var codeBlockRe = regexp.MustCompile("(?s)```.*?```")

// Sanitize removes fenced code and markdown decoration before synthesis.
// Fenced code becomes a spoken placeholder instead of being read aloud.
func Sanitize(md string) string {
	cleaned := codeBlockRe.ReplaceAllString(md, " Code block omitted. ")
	cleaned = strings.NewReplacer("*", "", "#", "", "`", "", "_", "").Replace(cleaned)
	return strings.TrimSpace(cleaned)
}
