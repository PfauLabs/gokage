// Command app talks to a server.
package main

import (
	"fmt"

	"example.com/chat/wire"
)

func main() {
	m := wire.Message{Text: "hello"}
	fmt.Printf("%q\n", wire.Encode(m))
}

// Hosts is exported, but nobody can import a command.
func Hosts() []string { return []string{"localhost"} }
