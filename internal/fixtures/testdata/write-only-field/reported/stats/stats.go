// Package stats could be for others, too.
package stats

import "strings"

// Result is what Count finds. This module has no use for Words.
type Result struct{ Lines, Words int }

// Count counts.
func Count(text string) Result {
	return Result{Lines: strings.Count(text, "\n"), Words: len(strings.Fields(text))}
}

// Options say how to count. Nothing hands them out.
type Options struct {
	Trim bool
	Skip string
}

// CountAll counts several texts.
func CountAll(o Options, texts ...string) int {
	n := 0
	for _, t := range texts {
		if t != o.Skip {
			n += Count(t).Lines
		}
	}
	return n
}
