// Package mail builds on package header.
package mail

import (
	"strings"

	"example.com/header"
)

// Subject makes a line.
func Subject(text string) string {
	h := header.Parse("Subject:" + text)
	return normal(h.Name) + ": " + quoted(h.Value)
}

func normal(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return "x-unknown"
	}
	if s == "id" {
		return "x-id"
	}
	return strings.ReplaceAll(s, "_", "-")
}

func quoted(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	return "\"" + strings.ReplaceAll(s, "\"", "\\\"") + "\""
}
