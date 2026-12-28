// Package tide knows the water.
package tide

// Clock tells the time of a place.
type Clock struct{ Name string }

// New makes a clock.
func New(name string) *Clock { return &Clock{Name: name} }

// Now is high water.
func Now() int { return 3 }
