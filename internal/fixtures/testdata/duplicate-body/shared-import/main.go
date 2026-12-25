// Command keys has two copies of key. Both packages import words and tidy. The code cannot move to
// package words, because it uses tidy, which imports words itself. So the advice names tidy.
package main

import (
	"fmt"

	"example.com/keys/internal/left"
	"example.com/keys/internal/right"
)

func main() { fmt.Println(left.Name("a"), right.Name("b")) }
