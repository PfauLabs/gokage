// Package seq works on slices.
package seq

// Ordered is a constraint.
type Ordered[T any] interface{ Less(T) bool }

// Largest is called with a type argument that nobody writes down.
func Largest[T Ordered[T]](items []T) T {
	best := items[0]
	for _, x := range items[1:] {
		if best.Less(x) {
			best = x
		}
	}
	return best
}

// Map is used.
func Map[A, B any](items []A, f func(A) B) []B {
	out := make([]B, 0, len(items))
	for _, x := range items {
		out = append(out, f(x))
	}
	return out
}

// Filter is not.
func Filter[T any](items []T, keep func(T) bool) []T {
	var out []T
	for _, x := range items {
		if keep(x) {
			out = append(out, x)
		}
	}
	return out
}

// Stack is used as Stack[int].
type Stack[T any] struct{ items []T }

// Push is called on a Stack[int].
func (s *Stack[T]) Push(x T) { s.items = append(s.items, x) }

// Len is too.
func (s *Stack[T]) Len() int { return len(s.items) }

// Pop is not.
func (s *Stack[T]) Pop() T {
	x := s.items[len(s.items)-1]
	s.items = s.items[:len(s.items)-1]
	return x
}
