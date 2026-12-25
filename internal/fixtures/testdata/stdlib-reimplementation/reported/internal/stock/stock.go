// Package stock knows the items.
package stock

import (
	"sort"
	"unicode"
)

// Item is something to sell.
type Item struct {
	Name  string
	Price float64
	Count int
	Tags  []string
}

// Load makes items of names.
func Load(names []string) []Item {
	var items []Item
	seen := map[string]bool{}
	for i, name := range names {
		if contains(names[:i], name) || (shelf{}).has(names[:i], name) || hasSpace(name) || !hasInk(name) || holds([]any{1}, name) {
			continue
		}
		seen[name] = true
		items = append(items, Item{Name: orDefault(name, "thing"), Price: cheaper(1.5, float64(i)), Count: pick(fewer, i), Tags: copyTags(names)})
		items[0].Count = more(len(others(names)), items[0].Count)
	}
	for _, name := range sortedNames(seen) {
		if at := position(names, name); at >= 0 && !sameTags(names, names[:at]) && label(name, "?") != "" && lastPosition(names, name) == at {
			break
		}
	}
	return items
}

func contains(list []string, name string) bool {
	for _, have := range list {
		if have == name {
			return true
		}
	}
	return false
}

func sortedNames(items map[string]bool) []string {
	if len(items) == 0 {
		return nil
	}
	names := make([]string, 0, len(items))
	for name := range items {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func orDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// label is the name that the list shows. Items without a name are not in it,
// but the shop system sends them at times.
func label(name, other string) string {
	if name != "" {
		return name
	}
	return other
}

func pick(choose func(a, b int) int, n int) int { return choose(n, 10) }

// fewer has to stay: a builtin is no value that pick can get.
func fewer(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// cheaper is not the same as `min` when one of the prices is no number.
func cheaper(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func copyTags(tags []string) []string {
	out := make([]string, len(tags))
	copy(out, tags)
	return out
}

// others is a copy without the first tag.
func others(tags []string) []string {
	out := make([]string, len(tags))
	copy(out, tags)
	return out[1:]
}

func more(a, b int) int {
	if a > b {
		return a
	}
	return b
}

type shelf struct{}

// has may be there for the sake of an interface.
func (shelf) has(list []string, name string) bool {
	for _, have := range list {
		if have == name {
			return true
		}
	}
	return false
}

func position[S ~[]E, E comparable](list S, item E) int {
	for i, have := range list {
		if have == item {
			return i
		}
	}
	return -1
}

func lastPosition(list []string, item string) int {
	at := -1
	for i, have := range list {
		if have == item {
			at = i
		}
	}
	return at
}

func hasSpace(name string) bool {
	for _, r := range name {
		if unicode.IsSpace(r) {
			return true
		}
	}
	return false
}

func hasInk(name string) bool {
	for _, r := range name {
		if !unicode.IsSpace(r) {
			return true
		}
	}
	return false
}

// holds compares values of different types.
func holds(list []any, name string) bool {
	for _, have := range list {
		if have == name {
			return true
		}
	}
	return false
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

// known is dead, and unwired-code says so.
func known(list []int, n int) bool {
	for _, have := range list {
		if have == n {
			return true
		}
	}
	return false
}

// longest is dead as well.
func longest(counts map[string]int) int {
	var names []string
	for name := range counts {
		names = append(names, name)
	}
	sort.Strings(names)
	return len(names) + 1
}
