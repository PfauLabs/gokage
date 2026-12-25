// Package resize computes sizes.
package resize

import "os"

// Scaler is implemented by a value, not by a pointer.
type Scaler interface{ Scale(width int) int }

// Twice takes a Scaler, but the package is internal, so nobody else can hand one in.
func Twice(by Scaler, width int) int { return by.Scale(by.Scale(width)) }

// Half divides by two.
type Half struct{}

// Scale is the method of a Scaler.
func (Half) Scale(width int) int { return width / 2 }

// Name is found by Describe.
func (Half) Name() string { return "half" }

// named is an optional method: Describe asks whether a value has it.
type named interface{ Name() string }

// Describe works with any value.
func Describe(v any) string {
	if n, ok := v.(named); ok {
		return n.Name()
	}
	return "unknown"
}

// anything has no method that could be called on a type instead.
type anything interface{}

// Opener is implemented by a type that main cannot name.
type Opener interface {
	Open(name string) (string, error)
}

type files struct{ last anything }

// Files opens files.
func Files() Opener { return &files{} }

func (f *files) Open(name string) (string, error) {
	info, err := os.Stat(name)
	if err != nil {
		return "", err
	}
	f.last = info
	return info.Name(), nil
}

// Side is the length of an edge.
type Side int

// Area is what Sum needs.
func (s Side) Area() int { return int(s * s) }

// square lists a type, so it can only be a constraint.
type square interface {
	~int
	Area() int
}

// Sum adds areas.
func Sum[T square](sides ...T) int {
	total := 0
	for _, s := range sides {
		total += s.Area()
	}
	return total
}
