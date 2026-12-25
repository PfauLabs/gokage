// Package out knows what goes out.
package out

import (
	"sort"
	"unicode"
)

// Trays has one for each name.
func Trays(names []string) []string {
	seen := map[string]int{}
	for i, name := range names {
		if has(names[:i], name) || strange(name) || same(names, names[:i]) {
			seen[name] = place(names, name)
		}
	}
	return keys(seen)
}

func has(list []string, name string) bool {
	for _, have := range list {
		if have == name {
			return true
		}
	}
	return false
}

func keys(m map[string]int) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func same(a, b []string) bool {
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

func strange(name string) bool {
	for _, r := range name {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

func place(list []string, name string) int {
	for i, have := range list {
		if have == name {
			return i
		}
	}
	return -1
}
