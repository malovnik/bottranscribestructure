package main

import (
	"strings"
	"unicode/utf8"
)

// SplitForTelegram splits text into chunks that fit within limit runes each.
// It prefers to break on paragraph boundaries, then sentences, then words,
// falling back to a raw rune cut when a single token exceeds the limit.
func SplitForTelegram(text string, limit int) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	if utf8.RuneCountInString(text) <= limit {
		return []string{text}
	}

	var chunks []string
	remaining := text
	for utf8.RuneCountInString(remaining) > limit {
		cut := findCutIndex(remaining, limit)
		chunk := strings.TrimSpace(remaining[:cut])
		if chunk != "" {
			chunks = append(chunks, chunk)
		}
		remaining = strings.TrimLeft(remaining[cut:], " \n\t")
	}
	if rest := strings.TrimSpace(remaining); rest != "" {
		chunks = append(chunks, rest)
	}
	return chunks
}

// findCutIndex returns the byte index at which to split `s` so the prefix
// contains at most `limit` runes and ends on the best available boundary.
func findCutIndex(s string, limit int) int {
	runeCount := 0
	byteAtLimit := len(s)
	for i := range s {
		if runeCount == limit {
			byteAtLimit = i
			break
		}
		runeCount++
	}
	window := s[:byteAtLimit]

	if idx := strings.LastIndex(window, "\n\n"); idx > limit/3 {
		return idx + 2
	}
	if idx := strings.LastIndex(window, "\n"); idx > limit/3 {
		return idx + 1
	}
	for _, sep := range []string{". ", "! ", "? ", "… "} {
		if idx := strings.LastIndex(window, sep); idx > limit/3 {
			return idx + len(sep)
		}
	}
	if idx := strings.LastIndex(window, " "); idx > limit/3 {
		return idx + 1
	}
	return byteAtLimit
}
