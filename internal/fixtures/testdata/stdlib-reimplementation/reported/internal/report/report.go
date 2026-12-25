// Package report writes the list of items.
package report

import (
	"strings"

	"example.com/stock/internal/stock"
)

// Lines gives one line for each item.
func Lines(items []stock.Item) string {
	var out []string
	for _, item := range items {
		if !sameTags(item.Tags, nil) {
			out = append(out, item.Name)
		}
	}
	return strings.Join(out, "\n")
}

func sameTags(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
