// Package wire could be for others, too.
package wire

// Kind is what a message is.
type Kind int

// The kinds.
const (
	Nothing Kind = iota
	Hello
	Goodbye
)

// Text names a kind.
func Text(k Kind) string {
	if k == Goodbye {
		return "goodbye"
	}
	return "hello"
}
