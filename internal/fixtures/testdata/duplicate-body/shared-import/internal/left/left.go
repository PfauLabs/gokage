// Package left makes names.
package left

import (
	"strings"

	"example.com/keys/internal/tidy"
	"example.com/keys/internal/words"
)

// Name gives a name.
func Name(s string) string { return key(s) + words.Dot(s) + "left" }

func key(s string) string {
	s = tidy.Clean(strings.TrimSpace(s))
	if s == "" {
		return "none"
	}
	s = strings.ReplaceAll(s, "_", "-")
	s = strings.ReplaceAll(s, ":", "-")
	return strings.ToLower(s)
}
