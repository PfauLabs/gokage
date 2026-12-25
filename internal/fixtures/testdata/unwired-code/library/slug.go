// Package slug turns titles into parts of addresses. The package at the root of a module can
// be imported, so gokage leaves its exported names alone and says so in a note.
package slug

import (
	"strings"

	"example.com/slug/internal/ascii"
)

// Make is what users of the library call.
func Make(title string) string {
	return strings.Join(strings.Fields(ascii.Fold(title)), "-")
}

// Valid has no use here, so the note counts it.
func Valid(s string) bool { return s == Make(s) }

// Options is used by Default only.
type Options struct{ Separator string }

// WithSeparator is a method of a public type.
func (o Options) WithSeparator(s string) Options {
	o.Separator = s
	return o
}

// Default is an exported variable.
var Default = Options{Separator: "-"}

// shorten is not exported, so no other module can use it.
func shorten(s string, n int) string { return s[:min(n, len(s))] }
