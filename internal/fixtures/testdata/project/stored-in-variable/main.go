// Command stored keeps a parameter in a package variable that is a struct, which the SSA form
// writes to without a value that knows its users.
package main

import "fmt"

var last struct{ value any }

func remember(v any) { last.value = v }

func main() {
	remember(1)
	remember("two")
	fmt.Println(last.value)
}
