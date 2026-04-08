package main

import (
	"regexp"
	"strings"
)

var (
	htmlEscaper = strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
	)
	boldMarkdown = regexp.MustCompile(`\*\*([^*\n]+?)\*\*`)
)

// EscapeHTML escapes text for Telegram HTML parse_mode.
func EscapeHTML(s string) string {
	return htmlEscaper.Replace(s)
}

// FormatStructured converts Gemini's markdown-ish output to Telegram HTML.
// Steps: HTML-escape everything, then re-introduce <b>…</b> tags from **…**.
// This guarantees no tag injection from the model output.
func FormatStructured(raw string) string {
	escaped := EscapeHTML(raw)
	return boldMarkdown.ReplaceAllString(escaped, "<b>$1</b>")
}
