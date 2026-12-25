// Command slug prints a slug. A command does not turn the module into an application, because
// the package at the root can still be imported.
package main

import (
	"fmt"
	"os"
	"strings"

	"example.com/slug"
)

func main() { fmt.Println(slug.Make(strings.Join(os.Args[1:], " "))) }

// Usage is exported, but nobody can import a command.
func Usage() string { return "usage: slug <title>" }
