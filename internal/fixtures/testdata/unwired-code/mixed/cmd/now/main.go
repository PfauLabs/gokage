// Command now prints the time. It uses one of three public packages, too few to call the
// module an application.
package main

import (
	"fmt"

	"example.com/toolbox/clock"
)

func main() { fmt.Println(clock.Now()) }
