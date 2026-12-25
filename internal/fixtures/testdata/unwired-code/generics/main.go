// Command pipeline uses generic types and functions of its own.
package main

import (
	"fmt"
	"strings"

	"example.com/pipeline/internal/seq"
)

type word string

// Less is alive: seq.Largest calls it through its constraint.
func (w word) Less(o word) bool { return len(w) < len(o) }

// Shout is not part of the constraint.
func (w word) Shout() string { return strings.ToUpper(string(w)) }

func main() {
	words := seq.Map([]string{"a", "bcd", "ef"}, func(s string) word { return word(s) })
	fmt.Println(seq.Largest(words))

	var s seq.Stack[int]
	s.Push(1)
	fmt.Println(s.Len())
}
