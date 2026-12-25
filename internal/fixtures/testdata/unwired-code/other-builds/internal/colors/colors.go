// Package colors is used by the module in tools/ only.
package colors

import "example.com/term/internal/light"

// Palette is named there.
func Palette() []light.Lamp { return []light.Lamp{{Name: "red"}, {Name: "blue"}} }

// Names is not. A file that does not import this package has a parameter of that name.
func Names() string { return "red blue" }

// faint is a variable in the module that uses this package. It cannot mean this one.
func faint() bool { return false }
