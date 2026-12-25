// Package light has a type whose values the module in tools/ gets from package colors.
package light

// Lamp has a color.
type Lamp struct{ Name string }

// Shine is called there, without an import of this package.
func (l Lamp) Shine() string { return l.Name }

// Dim is not.
func (l Lamp) Dim() string { return "dark " + l.Name }

// Shines has a similar name.
func Shines() bool { return true }
