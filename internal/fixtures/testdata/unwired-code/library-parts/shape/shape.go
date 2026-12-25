// Package shape is a part of a library. In this project only the tests of draw import it, and its
// users are elsewhere, so that it is no helper for tests.
package shape

// Shape is one of the types below. Users pass them to their own code.
type Shape interface{ shape() }

// Circle is a Shape. Nothing here puts one into the interface.
type Circle struct{ Radius int }

func (Circle) shape() {}

// Area is for users.
func (c Circle) Area() int { return 3 * square(c.Radius) }

func square(n int) int { return n * n }

// cube is not used by anybody.
func cube(n int) int { return n * square(n) }
