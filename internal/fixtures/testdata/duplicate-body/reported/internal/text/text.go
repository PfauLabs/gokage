// Package text has helpers for strings.
package text

import "strings"

// Slug makes a part of an address.
func Slug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.ReplaceAll(s, " ", "-")
}

// words and terms are too short to be worth sharing within one package.
func words(s string) int {
	n := len(strings.Fields(s))
	return n + 1
}

func terms(s string) int {
	n := len(strings.Fields(s))
	return n + 1
}

// colors and shades are lists. They call nothing and decide nothing, so there is no logic that
// could drift apart.
func colors() []string {
	list := []string{"red", "green", "blue", "white", "black", "gray", "pink", "teal", "gold", "navy", "lime", "plum"}
	return list
}

func shades() []string {
	list := []string{"red", "green", "blue", "white", "black", "gray", "pink", "teal", "gold", "navy", "lime", "plum"}
	return list
}

// Width uses them all.
func Width(s string) int { return words(s) * terms(s) * len(colors()) * len(shades()) }

// Lower is one line. An import would cost more than the copy in package clip.
func Lower(s string) string { return strings.ToLower(strings.TrimSpace(strings.TrimPrefix(s, "the "))) }
