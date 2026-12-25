// Package in knows what comes in.
package in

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

// same has to stay: another program that builds on this one
// looks for it by its name.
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

// place is slices.Index, which not all of us know.
func place(list []string, name string) int {
	for i, have := range list {
		if have == name {
			return i
		}
	}
	return -1
}
