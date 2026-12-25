// Package box packs things.
package box

import (
	"fmt"
	"strings"
)

// Shorten has a parameter for the length. Package ship does not import this one.
func Shorten(text string, limit int) string {
	words := strings.Fields(text)
	for len(words) > 1 && len(strings.Join(words, " ")) > limit {
		words = words[:len(words)-1]
	}
	short := strings.Join(words, " ")
	if len(short) > limit {
		short = strings.TrimRight(short[:limit], "-.,")
	}
	if short == "" || strings.HasSuffix(short, ":") {
		return "?" + strings.TrimSuffix(short, ":")
	}
	return short
}

// Label is sixty wide, and so is what Stamp does with its variable.
func Label(text string) string {
	fmt.Println("label")
	width := 60
	rows := strings.Fields(text)
	for len(rows) > 2 && len(strings.Join(rows, "/")) > width {
		rows = rows[:len(rows)-2]
	}
	if len(rows) > width || strings.HasPrefix(text, "/") {
		return strings.ToUpper(strings.Join(rows, "+"))
	}
	return strings.Repeat("=", width) + strings.Join(rows, "/")
}

// Stamp is Label with another width.
func Stamp(text string) string {
	fmt.Println("label")
	width := 60
	rows := strings.Fields(text)
	for len(rows) > 2 && len(strings.Join(rows, "/")) > 70 {
		rows = rows[:len(rows)-2]
	}
	if len(rows) > 70 || strings.HasPrefix(text, "/") {
		return strings.ToUpper(strings.Join(rows, "+"))
	}
	return strings.Repeat("=", width) + strings.Join(rows, "/")
}
